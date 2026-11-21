package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const oauthAuthFlowTTL = 10 * time.Minute

type oauthStateRequest struct {
	Provider string          `json:"provider"`
	Intent   string          `json:"intent"`
	Aff      string          `json:"aff,omitempty"`
	Scope    string          `json:"scope,omitempty"`
	Context  json.RawMessage `json:"context,omitempty"`
}

type oauthFlowPayload struct {
	AffiliateCode   string                         `json:"affiliate_code,omitempty"`
	Verification    *service.OAuthVerificationFlow `json:"verification,omitempty"`
	Telegram        *oauth.TelegramOAuthFlow       `json:"telegram,omitempty"`
	PKCE            *oauth.PKCEFlow                `json:"pkce,omitempty"`
	SessionIdentity *service.AuthIdentity          `json:"session_identity,omitempty"`
	Authorization   *model.AuthFlowAuthorization   `json:"authorization,omitempty"`
}

// providerParams returns map with Provider key for i18n templates
func providerParams(name string) map[string]any {
	return map[string]any{"Provider": name}
}

// GenerateOAuthCode generates a state code for OAuth CSRF protection
func GenerateOAuthCode(c *gin.Context) {
	var request oauthStateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	request.Provider = strings.TrimSpace(request.Provider)
	request.Intent = strings.TrimSpace(request.Intent)
	request.Aff = strings.TrimSpace(request.Aff)
	if oauth.GetProvider(request.Provider) == nil ||
		(request.Intent != model.AuthFlowIntentLogin &&
			request.Intent != model.AuthFlowIntentBind &&
			request.Intent != model.AuthFlowIntentRefresh &&
			request.Intent != model.AuthFlowIntentVerify) ||
		len(request.Aff) > 32 ||
		(request.Intent != model.AuthFlowIntentLogin && request.Aff != "") ||
		(request.Intent != model.AuthFlowIntentVerify && (request.Scope != "" || len(request.Context) != 0)) {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	if request.Intent == model.AuthFlowIntentLogin && !requirePreAuthChallenge(c) {
		// 前置校验放在签发 state 这一步：回调必须消费服务端签发的 state，无法绕过。
		return
	}
	userID := 0
	sessionID := ""
	flowPayload := oauthFlowPayload{AffiliateCode: request.Aff}
	bindingStarted := false
	if provider := oauth.GetProvider(request.Provider); provider != nil && oauth.SupportsPKCE(provider) {
		// 客户端侧 PKCE：verifier 留在服务端，浏览器只拿到 S256 challenge。
		// 提供方（含本站 OIDC）会校验它，缺失即拒绝授权。
		flowPayload.PKCE = oauth.NewPKCEFlow()
	}
	if request.Provider == "telegram" {
		telegramFlow, err := oauth.NewTelegramOAuthFlow()
		if err != nil {
			writeSecurityOperationError(c, err)
			return
		}
		flowPayload.Telegram = telegramFlow
	}
	if request.Intent == model.AuthFlowIntentBind ||
		request.Intent == model.AuthFlowIntentRefresh ||
		request.Intent == model.AuthFlowIntentVerify {
		identity, ok := middleware.GetSessionAuthIdentity(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "绑定操作需要登录"})
			return
		}
		userID = identity.UserID
		sessionID = identity.SessionID
		if request.Intent == model.AuthFlowIntentBind {
			defer func() {
				recordUserSecurityAudit(c, userID, "user.binding_start", map[string]any{"provider": request.Provider, "success": bindingStarted})
			}()
			context, err := common.Marshal(service.AccountBindingContext{Provider: request.Provider})
			if err != nil {
				writeSecurityOperationError(c, err)
				return
			}
			flowPayload.Authorization = middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: service.VerificationScopeAccountBind, Context: context})
			if flowPayload.Authorization == nil {
				return
			}
			flowPayload.SessionIdentity = &identity
		}
		if flowPayload.Telegram != nil {
			if _, _, err := service.ValidateLoginSession(identity); err != nil {
				writeSecurityOperationError(c, err)
				return
			}
			flowPayload.SessionIdentity = &identity
		}
		if request.Intent == model.AuthFlowIntentVerify {
			verification, err := service.StartOAuthVerification(identity, service.VerificationOperation{Scope: request.Scope, Context: request.Context}, request.Provider)
			if err != nil {
				writeSecurityOperationError(c, err)
				return
			}
			flowPayload.Verification = verification
		}
	}
	payload, err := common.Marshal(flowPayload)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	expiresAt := time.Now().Add(oauthAuthFlowTTL)
	state, _, err := model.CreateAuthFlow(model.AuthFlowCreate{
		Purpose:   model.AuthFlowPurposeOAuth,
		Provider:  request.Provider,
		Intent:    request.Intent,
		UserId:    userID,
		SessionId: sessionID,
		Payload:   string(payload),
		ExpiresAt: expiresAt,
	})
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	bindingStarted = request.Intent == model.AuthFlowIntentBind
	data := gin.H{"flow_token": state, "expires_at": expiresAt.Unix()}
	if flowPayload.Telegram != nil {
		data["authorization_url"] = flowPayload.Telegram.AuthorizationURL(state)
	}
	if challenge := flowPayload.PKCE.Challenge(); challenge != "" {
		data["code_challenge"] = challenge
		data["code_challenge_method"] = "S256"
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
}

// HandleOAuth handles OAuth callback for all standard OAuth providers
func HandleOAuth(c *gin.Context) {
	providerName := c.Param("provider")
	provider := oauth.GetProvider(providerName)
	if provider == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": i18n.T(c, i18n.MsgOAuthUnknownProvider),
		})
		return
	}

	// 1. Validate state (CSRF protection)
	state := c.Query("state")
	pendingFlow, err := model.GetAuthFlow(state, model.AuthFlowMatch{
		Purpose:  model.AuthFlowPurposeOAuth,
		Provider: providerName,
	})
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"message": i18n.T(c, i18n.MsgOAuthStateInvalid),
		})
		return
	}

	consumeMatch := model.AuthFlowMatch{
		Purpose:  model.AuthFlowPurposeOAuth,
		Provider: providerName,
		Intent:   pendingFlow.Intent,
	}
	bindSucceeded, notificationFailed := false, false
	if pendingFlow.Intent == model.AuthFlowIntentBind {
		defer func() {
			recordUserSecurityAudit(c, pendingFlow.UserId, "user.binding_bind", map[string]any{"provider": providerName, "success": bindSucceeded, "notification_failed": notificationFailed})
		}()
	}
	// Bind, refresh and verification callbacks must use the dashboard session that started them.
	// A refresh re-consents an already-logged-in user without starting a new login session.
	if pendingFlow.Intent == model.AuthFlowIntentBind ||
		pendingFlow.Intent == model.AuthFlowIntentRefresh ||
		pendingFlow.Intent == model.AuthFlowIntentVerify {
		identity, ok := middleware.GetSessionAuthIdentity(c)
		if !ok || identity.UserID != pendingFlow.UserId || identity.SessionID != pendingFlow.SessionId {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"message": i18n.T(c, i18n.MsgOAuthStateInvalid),
			})
			return
		}
		consumeMatch.UserId = identity.UserID
		consumeMatch.SessionId = identity.SessionID
		if pendingFlow.Intent == model.AuthFlowIntentBind {
			var payload oauthFlowPayload
			if err := common.UnmarshalJsonStr(pendingFlow.Payload, &payload); err != nil {
				writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
				return
			}
			context, err := common.Marshal(service.AccountBindingContext{Provider: providerName})
			if err != nil {
				writeSecurityOperationError(c, err)
				return
			}
			if err := service.ValidateFlowAuthorization(identity, service.VerificationOperation{Scope: service.VerificationScopeAccountBind, Context: context}, payload.Authorization); err != nil {
				writeSecurityOperationError(c, err)
				return
			}
		}
	} else if pendingFlow.Intent != model.AuthFlowIntentLogin {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	// 3. Check if provider is enabled
	var telegramPayload oauthFlowPayload
	if providerName == "telegram" {
		if err := oauth.TelegramConfigurationError(); err != nil {
			writeSecurityOperationError(c, err)
			return
		}
		if err := common.UnmarshalJsonStr(pendingFlow.Payload, &telegramPayload); err != nil || telegramPayload.Telegram == nil {
			writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
			return
		}
		if pendingFlow.Intent != model.AuthFlowIntentLogin {
			identity, _ := middleware.GetSessionAuthIdentity(c)
			if telegramPayload.SessionIdentity == nil || *telegramPayload.SessionIdentity != identity {
				writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
				return
			}
			if _, _, err := service.ValidateLoginSession(identity); err != nil {
				writeSecurityOperationError(c, err)
				return
			}
		}
		c.Set(oauth.TelegramOAuthFlowContextKey, telegramPayload.Telegram)
	}
	if !provider.IsEnabled() {
		common.ApiErrorI18n(c, i18n.MsgOAuthNotEnabled, providerParams(provider.GetName()))
		return
	}

	// 4. Handle error from provider
	errorCode := c.Query("error")
	if errorCode != "" {
		if _, err := model.ConsumeAuthFlow(state, consumeMatch); err != nil {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "message": i18n.T(c, i18n.MsgOAuthStateInvalid)})
			return
		}
		errorDescription := c.Query("error_description")
		if errorDescription == "" {
			errorDescription = errorCode
		}
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": errorDescription,
		})
		return
	}
	if pendingFlow.Intent == model.AuthFlowIntentRefresh {
		handleOAuthRefresh(c, provider, pendingFlow, state)
		return
	}

	// 5. Exchange code for token
	// 客户端侧 PKCE：把本次流程的 verifier 交给 provider，换 token 时带上。
	if pendingFlow.Purpose == model.AuthFlowPurposeOAuth {
		var pkcePayload oauthFlowPayload
		if err := common.UnmarshalJsonStr(pendingFlow.Payload, &pkcePayload); err == nil {
			oauth.WithPKCEVerifier(c, pkcePayload.PKCE)
		}
	}
	code := c.Query("code")
	token, err := provider.ExchangeToken(c.Request.Context(), code, c)
	if err != nil {
		if providerName == "telegram" {
			writeSecurityOperationError(c, err)
			return
		}
		handleOAuthError(c, err)
		return
	}

	// 6. Get user info
	oauthUser, err := provider.GetUserInfo(c.Request.Context(), token)
	if err != nil {
		if providerName == "telegram" {
			writeSecurityOperationError(c, err)
			return
		}
		handleOAuthError(c, err)
		return
	}
	if pendingFlow.Intent == model.AuthFlowIntentBind {
		bindSucceeded, notificationFailed = handleOAuthBind(c, providerName, provider, oauthUser, pendingFlow, state, consumeMatch, token)
		return
	}
	flow, err := model.ConsumeAuthFlow(state, consumeMatch)
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": i18n.T(c, i18n.MsgOAuthStateInvalid)})
		return
	}

	switch flow.Intent {
	case model.AuthFlowIntentLogin:
		handleOAuthLogin(c, provider, oauthUser, token, flow)
	case model.AuthFlowIntentVerify:
		handleOAuthVerification(c, providerName, oauthUser, flow)
	}
}

func handleOAuthVerification(c *gin.Context, provider string, oauthUser *oauth.OAuthUser, flow *model.AuthFlow) {
	var payload oauthFlowPayload
	if err := common.UnmarshalJsonStr(flow.Payload, &payload); err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	identity, _ := middleware.GetSessionAuthIdentity(c)
	proof, err := service.FinishOAuthVerification(identity, provider, oauthUser.ProviderUserID, payload.Verification)
	if err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	recordUserSecurityAudit(c, identity.UserID, "user.security_verify", map[string]any{"method": proof.Method, "scope": proof.Scope, "provider": provider})
	common.ApiSuccess(c, proof)
}

func handleOAuthLogin(c *gin.Context, provider oauth.Provider, oauthUser *oauth.OAuthUser, token *oauth.OAuthToken, flow *model.AuthFlow) {
	// 7. Find or create user
	var payload oauthFlowPayload
	if err := common.UnmarshalJsonStr(flow.Payload, &payload); err != nil {
		writeSecurityOperationError(c, err)
		return
	}
	user, migration, err := findOrCreateOAuthUser(c, provider, oauthUser, token, payload.AffiliateCode)
	if err != nil {
		if errors.Is(err, model.ErrEmailAlreadyTaken) {
			common.ApiErrorI18n(c, i18n.MsgUserEmailAlreadyTaken)
			return
		}
		switch err.(type) {
		case *OAuthUserDeletedError:
			common.ApiErrorLoginDenied(c, common.LoginStatusUserDeleted, i18n.MsgOAuthUserDeleted, "")
		case *OAuthRegistrationDisabledError:
			common.ApiErrorLoginDenied(c, common.LoginStatusRegistrationDisabled, i18n.MsgUserRegisterDisabled, "")
		case *OAuthEmailAlreadyTakenError:
			common.ApiErrorI18n(c, i18n.MsgUserEmailAlreadyTaken)
		case *OAuthLegacyBindingNotConfirmedError:
			common.ApiErrorI18n(c, i18n.MsgOAuthNotAutoLinked, providerParams(provider.GetName()))
		default:
			writeSecurityOperationError(c, err)
		}
		return
	}

	// 8. Check user status
	if user.Status != common.UserStatusEnabled {
		common.ApiErrorLoginDenied(c, common.LoginStatusUserDisabled, i18n.MsgOAuthUserBanned, user.Remark)
		return
	}

	// 8.5 Persist the OAuth tokens (LinuxDO only) so the trust level can be
	// refreshed silently later without another consent.
	persistLinuxDOToken(provider, user, token)

	// 9. Setup login
	setupLogin(user, migration, c)
}

// handleOAuthBind handles binding OAuth account to existing user
func handleOAuthBind(c *gin.Context, providerName string, provider oauth.Provider, oauthUser *oauth.OAuthUser, flow *model.AuthFlow, state string, match model.AuthFlowMatch, token *oauth.OAuthToken) (bool, bool) {
	identity, ok := middleware.GetSessionAuthIdentity(c)
	if !ok {
		writeSecurityOperationError(c, service.ErrAuthTokenInvalid)
		return false, false
	}
	var payload oauthFlowPayload
	if err := common.UnmarshalJsonStr(flow.Payload, &payload); err != nil {
		writeSecurityOperationError(c, model.ErrAuthFlowInvalid)
		return false, false
	}
	context, err := common.Marshal(service.AccountBindingContext{Provider: providerName})
	if err != nil {
		writeSecurityOperationError(c, err)
		return false, false
	}
	// Recheck after the external provider round trip, then validate the session
	// under the transaction's locks before consuming the flow and writing.
	if err := service.ValidateFlowAuthorization(identity, service.VerificationOperation{Scope: service.VerificationScopeAccountBind, Context: context}, payload.Authorization); err != nil {
		writeSecurityOperationError(c, err)
		return false, false
	}
	if provider.IsUserIDTaken(oauthUser.ProviderUserID) {
		common.ApiErrorI18n(c, i18n.MsgOAuthAlreadyBound, providerParams(provider.GetName()))
		return false, false
	}
	_, err = model.ConsumeAuthFlowWithAction(state, match, func(tx *gorm.DB, _ *model.AuthFlow) error {
		if providerName == "telegram" {
			return model.BindTelegramForSessionWithTx(tx, identity, oauthUser.ProviderUserID)
		}
		if custom, ok := provider.(*oauth.GenericOAuthProvider); ok {
			return model.UpdateUserOAuthBindingForSessionWithTx(tx, identity, custom.GetProviderId(), oauthUser.ProviderUserID)
		}
		return model.UpdateUserBindColumnForSessionWithTx(tx, identity, provider.ProviderUserIDColumn(), oauthUser.ProviderUserID)
	})
	if err != nil {
		writeSecurityOperationError(c, err)
		return false, false
	}
	user, err := model.GetUserById(identity.UserID, false)
	if err != nil {
		writeSecurityOperationError(c, err)
		return true, true
	}
	// Persist LinuxDO OAuth tokens so the bound account's trust level can be
	// refreshed silently later.
	persistLinuxDOToken(provider, user, token)
	notificationFailed := !notifyOAuthChange(c, user.Id, "绑定", provider.GetName())
	common.ApiSuccessI18n(c, i18n.MsgOAuthBindSuccess, gin.H{"action": "bind", "notification_warning": notificationFailed})
	return true, notificationFailed
}

// persistLinuxDOToken stores the OAuth tokens for LinuxDO accounts (a no-op for
// other providers) so their trust level can be refreshed silently later. Token
// persistence is best-effort: a failure only degrades silent refresh, never the
// login or bind itself.
func persistLinuxDOToken(provider oauth.Provider, user *model.User, token *oauth.OAuthToken) {
	if user == nil || token == nil {
		return
	}
	if _, ok := provider.(*oauth.LinuxDOProvider); !ok {
		return
	}
	expiresAt := time.Now().Add(time.Duration(token.ExpiresIn) * time.Second).Unix()
	if err := model.PersistLinuxDOTokens(user.Id, token.AccessToken, token.RefreshToken, expiresAt); err != nil {
		common.SysError(fmt.Sprintf("[OAuth-LinuxDO] failed to persist tokens for user %d: %s", user.Id, err.Error()))
	}
}

// handleOAuthRefresh handles the refresh-consent callback: the user re-authorizes
// with Linux Do so their trust level and the stored OAuth tokens can be
// refreshed. Unlike login it does NOT setup a new session — the user stays on
// their existing login.
func handleOAuthRefresh(c *gin.Context, provider oauth.Provider, pendingFlow *model.AuthFlow, state string) {
	lp, ok := provider.(*oauth.LinuxDOProvider)
	if !ok {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	code := c.Query("code")
	token, err := lp.ExchangeToken(c.Request.Context(), code, c)
	if err != nil {
		handleOAuthError(c, err)
		return
	}

	oauthUser, err := lp.GetUserInfoForRefresh(c.Request.Context(), token)
	if err != nil {
		handleOAuthError(c, err)
		return
	}

	if _, err := model.ConsumeAuthFlow(state, model.AuthFlowMatch{
		Purpose:   model.AuthFlowPurposeOAuth,
		Provider:  pendingFlow.Provider,
		Intent:    model.AuthFlowIntentRefresh,
		UserId:    pendingFlow.UserId,
		SessionId: pendingFlow.SessionId,
	}); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": i18n.T(c, i18n.MsgOAuthStateInvalid)})
		return
	}

	user := model.User{Id: pendingFlow.UserId}
	if err := user.FillUserById(); err != nil {
		common.ApiError(c, err)
		return
	}

	applyLinuxDOProfile(&user, oauthUser, false)
	persistLinuxDOToken(provider, &user, token)

	common.ApiSuccessI18n(c, i18n.MsgOAuthBindSuccess, gin.H{
		"action":      "refresh",
		"trust_level": user.LinuxDOTrustLevel,
		"group":       user.Group,
	})
}

// RefreshLinuxDOTrustLevel is the silent manual refresh endpoint. It uses the
// stored LinuxDO refresh token to pull the latest trust level without any user
// interaction. When the stored token is missing/revoked it returns a
// "reauth_required" code so the client falls back to the interactive
// refresh-consent flow.
func RefreshLinuxDOTrustLevel(c *gin.Context) {
	identity, ok := middleware.GetSessionAuthIdentity(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "message": "登录状态已失效"})
		return
	}

	user := model.User{Id: identity.UserID}
	if err := user.FillUserById(); err != nil {
		common.ApiError(c, err)
		return
	}
	if user.LinuxDOId == "" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}

	_, refresh, _, err := model.LoadLinuxDOTokens(user.Id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if refresh == "" {
		// 200 + business code so the client interceptor does not treat this as a
		// session-expiry 401 (which would refresh + replay the request).
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"code":    "reauth_required",
			"message": "需要重新授权以刷新 LinuxDo 等级",
		})
		return
	}

	provider := &oauth.LinuxDOProvider{}
	token, err := provider.RefreshAccessToken(c.Request.Context(), refresh)
	if err != nil {
		if errors.Is(err, oauth.ErrLinuxDOTokenInvalid) {
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"code":    "reauth_required",
				"message": "需要重新授权以刷新 LinuxDo 等级",
			})
			return
		}
		handleOAuthError(c, err)
		return
	}

	oauthUser, err := provider.GetUserInfoForRefresh(c.Request.Context(), token)
	if err != nil {
		handleOAuthError(c, err)
		return
	}

	applyLinuxDOProfile(&user, oauthUser, false)
	persistLinuxDOToken(provider, &user, token)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"action":      "refresh",
			"trust_level": user.LinuxDOTrustLevel,
			"group":       user.Group,
		},
	})
}

// findOrCreateOAuthUser finds the existing user or creates a new one. For a
// legacy GitHub binding that still waits for the login verification, it also
// returns the rewrite to carry into the challenge.
func findOrCreateOAuthUser(c *gin.Context, provider oauth.Provider, oauthUser *oauth.OAuthUser, token *oauth.OAuthToken, affiliateCode string) (*model.User, *service.LegacyGitHubMigration, error) {
	user := &model.User{}
	if provider.ProviderUserIDColumn() == "telegram_id" {
		err := provider.FillUserByProviderID(user, oauthUser.ProviderUserID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, oauth.ErrTelegramAccountNotBound
		}
		return user, nil, err
	}

	// Check if user already exists with new ID
	if provider.IsUserIDTaken(oauthUser.ProviderUserID) {
		err := provider.FillUserByProviderID(user, oauthUser.ProviderUserID)
		if err != nil {
			return nil, nil, err
		}
		// Check if user has been deleted
		if user.Id == 0 {
			return nil, nil, &OAuthUserDeletedError{}
		}
		if _, ok := provider.(*oauth.LinuxDOProvider); ok {
			applyLinuxDOProfile(user, oauthUser, false)
		}
		if oauthUser.Avatar != "" {
			if err := user.SyncOAuthAvatar(oauthUser.Avatar); err != nil {
				common.SysError(fmt.Sprintf("[OAuth] failed to sync avatar for user %d: %s", user.Id, err.Error()))
			}
		}
		return user, nil, nil
	}

	// Legacy GitHub bindings stored the login name, which only points at a
	// candidate account. Values that are all digits are already numeric account
	// IDs and never take part in the comparison.
	legacyID, _ := oauthUser.Extra["legacy_id"].(string)
	if strings.ContainsFunc(legacyID, func(r rune) bool { return r < '0' || r > '9' }) && provider.IsUserIDTaken(legacyID) {
		if err := provider.FillUserByProviderID(user, legacyID); err != nil {
			return nil, nil, err
		}
		if user.Id != 0 {
			state, err := model.GetUserVerificationState(user.Id)
			if err != nil {
				return nil, nil, err
			}
			if state.HasTwoFA || state.HasPasskey {
				// The rewrite is written in the transaction that issues the session
				// once the login verification completes.
				return user, &service.LegacyGitHubMigration{GitHubID: oauthUser.ProviderUserID, LegacyID: legacyID}, nil
			}
			// Without a second factor, one of the addresses the provider has
			// confirmed must match the account email. The list is fetched only here
			// and never recorded.
			reason, matched := "no_matching_evidence", false
			if emailProvider, ok := provider.(oauth.VerifiedEmailProvider); ok && user.Email != "" {
				emails, err := emailProvider.GetVerifiedEmails(c.Request.Context(), token)
				if err != nil {
					common.SysError(fmt.Sprintf("[OAuth] Failed to load verified emails for user %d: %s", user.Id, err.Error()))
					reason = "verified_emails_unavailable"
				}
				accountEmail := model.NormalizeEmail(user.Email)
				matched = slices.ContainsFunc(emails, func(email string) bool { return model.NormalizeEmail(email) == accountEmail })
			}
			if !matched {
				recordLegacyGitHubBindingAudit(c, user, false, map[string]any{"legacy_id": legacyID, "provider_user_id": oauthUser.ProviderUserID, "reason": reason})
				return nil, nil, &OAuthLegacyBindingNotConfirmedError{}
			}
			written := false
			err = model.DB.Transaction(func(tx *gorm.DB) error {
				var err error
				written, err = model.MigrateLegacyGitHubBindingWithTx(tx, user.Id, legacyID, oauthUser.ProviderUserID)
				return err
			})
			if err != nil {
				return nil, nil, err
			}
			if written {
				user.GitHubId = oauthUser.ProviderUserID
				notificationFailed := !notifyOAuthChange(c, user.Id, "绑定", provider.GetName())
				recordLegacyGitHubBindingAudit(c, user, true, map[string]any{
					"legacy_id": legacyID, "provider_user_id": oauthUser.ProviderUserID,
					"verified_email_matched": true, "notification_failed": notificationFailed,
				})
			}
			return user, nil, nil
		}
	}

	// User doesn't exist, create new user if registration is enabled
	if !common.RegisterEnabled {
		return nil, nil, &OAuthRegistrationDisabledError{}
	}

	// Set up new user
	user.Username = provider.GetProviderPrefix() + strconv.Itoa(model.GetMaxUserId()+1)

	if oauthUser.Username != "" {
		if exists, err := model.CheckUserExistOrDeleted(oauthUser.Username, ""); err == nil && !exists {
			// 防止索引退化
			if len(oauthUser.Username) <= model.UserNameMaxLength {
				user.Username = oauthUser.Username
			}
		}
	}

	if oauthUser.DisplayName != "" {
		user.DisplayName = oauthUser.DisplayName
	} else if oauthUser.Username != "" {
		user.DisplayName = oauthUser.Username
	} else {
		user.DisplayName = provider.GetName() + " User"
	}
	// LinuxDO 的 email 是 @privaterelay.linux.do 隐私中继地址，只作为站外通知地址，
	// 不写进账户邮箱：用户仍可自己填一个传统邮箱，两者并存。
	if _, isLinuxDO := provider.(*oauth.LinuxDOProvider); !isLinuxDO && oauthUser.Email != "" {
		user.Email = model.NormalizeEmail(oauthUser.Email)
		if err := model.EnsureEmailAvailable(user.Email, 0); err != nil {
			if errors.Is(err, model.ErrEmailAlreadyTaken) {
				return nil, nil, &OAuthEmailAlreadyTakenError{}
			}
			return nil, nil, err
		}
	}
	user.Role = common.RoleCommonUser
	user.Status = common.UserStatusEnabled
	user.Group = common.DefaultUserGroup
	user.Avatar = oauthUser.Avatar
	if _, ok := provider.(*oauth.LinuxDOProvider); ok {
		applyLinuxDOProfile(user, oauthUser, true)
	}

	// Handle affiliate code
	inviterId := 0
	if affiliateCode != "" && operation_setting.AffiliateProgramEnabled {
		inviterId, _ = model.GetUserIdByAffCode(affiliateCode)
	}

	// Use transaction to ensure user creation and OAuth binding are atomic
	if genericProvider, ok := provider.(*oauth.GenericOAuthProvider); ok {
		// Custom provider: create user and binding in a transaction
		err := model.DB.Transaction(func(tx *gorm.DB) error {
			// Create user
			if err := user.InsertWithTx(tx, inviterId); err != nil {
				return err
			}
			// 激活制开启时，首次 OAuth 建号为"待激活"临时账号（default:1 吞零值，须显式置 0）。
			if common.InviteCodeRegisterEnabled {
				if err := tx.Model(&model.User{}).Where("id = ?", user.Id).Update("activated", 0).Error; err != nil {
					return err
				}
			}

			// Create OAuth binding
			binding := &model.UserOAuthBinding{
				UserId:         user.Id,
				ProviderId:     genericProvider.GetProviderId(),
				ProviderUserId: oauthUser.ProviderUserID,
			}
			if err := model.CreateUserOAuthBindingWithTx(tx, binding); err != nil {
				return err
			}

			return nil
		})
		if err != nil {
			return nil, nil, err
		}

		// Perform post-transaction tasks (logs, sidebar config, inviter rewards)
		user.FinalizeOAuthUserCreation(inviterId)
	} else {
		// Built-in provider: create user and update provider ID in a transaction
		err := model.DB.Transaction(func(tx *gorm.DB) error {
			// Create user
			if err := user.InsertWithTx(tx, inviterId); err != nil {
				return err
			}
			// 激活制开启时，首次 OAuth 建号为"待激活"临时账号（default:1 吞零值，须显式置 0）。
			if common.InviteCodeRegisterEnabled {
				if err := tx.Model(&model.User{}).Where("id = ?", user.Id).Update("activated", 0).Error; err != nil {
					return err
				}
			}

			// Set the provider user ID on the user model and update
			provider.SetProviderUserID(user, oauthUser.ProviderUserID)
			if err := tx.Model(user).Updates(map[string]any{
				"github_id":   user.GitHubId,
				"discord_id":  user.DiscordId,
				"oidc_id":     user.OidcId,
				"linux_do_id": user.LinuxDOId,
				"wechat_id":   user.WeChatId,
				"telegram_id": user.TelegramId,
			}).Error; err != nil {
				return err
			}

			return nil
		})
		if err != nil {
			return nil, nil, err
		}

		// Perform post-transaction tasks
		user.FinalizeOAuthUserCreation(inviterId)
	}

	if _, isLinuxDO := provider.(*oauth.LinuxDOProvider); isLinuxDO {
		persistLinuxDONotifyEmail(user, oauthUser)
	}

	return user, nil, nil
}

// recordLegacyGitHubBindingAudit records the outcome of a legacy GitHub binding
// rewrite as an account binding event. No session exists yet on the login path,
// so the row carries the user's own role instead of the request context.
func recordLegacyGitHubBindingAudit(c *gin.Context, user *model.User, success bool, params map[string]any) {
	params["provider"], params["legacy_migration"], params["success"] = "github", true, success
	// 我方审计文案渲染在 common.AuditContentEN（上游为 controller.auditContentEN）。
	content, _ := common.AuditContentEN("user.binding_bind", params)
	model.RecordOperationAuditLog(user.Id, user.Role, content, c.ClientIP(), "user.binding_bind", params, nil, &model.AuditRequestInfo{
		Method: c.Request.Method, Route: c.FullPath(), Path: c.FullPath(), Status: c.Writer.Status(), Success: success,
	}, c)
}

// persistLinuxDONotifyEmail 把 Connect 下发的隐私邮箱存为站外通知地址（重新获取时覆盖）。
func persistLinuxDONotifyEmail(user *model.User, oauthUser *oauth.OAuthUser) {
	if user == nil || user.Id <= 0 || oauthUser == nil {
		return
	}
	address := strings.TrimSpace(oauthUser.Email)
	if address == "" {
		return
	}
	if err := model.SetUserNotifyEmail(user.Id, address, "linuxdo"); err != nil {
		common.SysError(fmt.Sprintf("[OAuth-LinuxDO] failed to persist notify email for user %d: %s", user.Id, err.Error()))
	}
}

// applyLinuxDOProfile persists the LinuxDO trust level and keeps the user's
// group in sync with the configured trust-level → group mapping. For existing
// users the group is only re-synced while it is still auto-managed (GroupAuto),
// so an administrator's manual override is never silently overwritten.
func applyLinuxDOProfile(user *model.User, oauthUser *oauth.OAuthUser, isNew bool) {
	if user == nil {
		return
	}
	if !isNew && user.Id > 0 {
		persistLinuxDONotifyEmail(user, oauthUser)
	}
	trustLevel, _ := oauthUser.Extra["trust_level"].(int)

	if isNew {
		// New LinuxDO user: record the trust level and, when a mapping is
		// configured, assign the mapped group and mark the group auto-managed.
		user.LinuxDOTrustLevel = trustLevel
		if len(common.LinuxDOGroupMapping) > 0 {
			user.GroupAuto = true
			user.Group = common.LinuxDOGroupForTrustLevel(trustLevel)
		}
		return
	}

	// Existing user: always refresh the trust level for display.
	group := ""
	if len(common.LinuxDOGroupMapping) > 0 && user.GroupAuto {
		group = common.LinuxDOGroupForTrustLevel(trustLevel)
	}
	if trustLevel == user.LinuxDOTrustLevel && (group == "" || group == user.Group) {
		return
	}
	if group == "" {
		group = user.Group // only the trust level changed; keep the current group
	}
	if err := model.SyncLinuxDOProfile(user, trustLevel, group, user.GroupAuto); err != nil {
		common.SysError(fmt.Sprintf("[OAuth-LinuxDO] failed to sync profile for user %d: %s", user.Id, err.Error()))
	}
}

// Error types for OAuth
type OAuthUserDeletedError struct{}

func (e *OAuthUserDeletedError) Error() string {
	return "user has been deleted"
}

type OAuthRegistrationDisabledError struct{}

func (e *OAuthRegistrationDisabledError) Error() string {
	return "registration is disabled"
}

type OAuthEmailAlreadyTakenError struct{}

func (e *OAuthEmailAlreadyTakenError) Error() string {
	return "email is already in use"
}

// OAuthLegacyBindingNotConfirmedError reports a legacy GitHub binding match that
// neither a second factor nor a confirmed provider email backed.
type OAuthLegacyBindingNotConfirmedError struct{}

func (e *OAuthLegacyBindingNotConfirmedError) Error() string {
	return "legacy binding was not confirmed"
}

// handleOAuthError handles OAuth errors and returns translated message
func handleOAuthError(c *gin.Context, err error) {
	switch e := err.(type) {
	case *oauth.OAuthError:
		common.ApiError(c, e.Message)
	case *oauth.AccessDeniedError:
		common.ApiErrorMsg(c, e.Message)
	case *oauth.TrustLevelError:
		common.ApiErrorI18n(c, i18n.MsgOAuthTrustLevelLow)
	case *oauth.LinuxDOBlacklistedError:
		common.ApiErrorLoginDenied(c, common.LoginStatusLinuxDOBlacklisted, i18n.MsgOAuthLinuxDOBlacklisted, "")
	default:
		if errors.Is(err, model.ErrUserLimitReached) {
			common.ApiErrorLoginDenied(c, common.LoginStatusUserLimitReached, i18n.MsgUserLimitReached, "")
			return
		}
		writeSecurityOperationError(c, err)
	}
}
