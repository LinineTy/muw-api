// @muw-owned
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import i18next from 'i18next'
import { toast } from 'sonner'

import {
  deleteFile,
  deleteImage,
  downloadFile,
  getFiles,
  getImages,
  uploadFile,
  uploadImage,
} from '../api'
import type { ImageAsset } from '../types'

export const imagesQueryKey = ['image-library']
export const filesQueryKey = ['file-library']

export function useImages() {
  return useQuery<ImageAsset[]>({
    queryKey: imagesQueryKey,
    queryFn: async () => {
      const res = await getImages()
      if (!res.success || !res.data) {
        throw new Error(res.message || i18next.t('Failed to load files'))
      }
      return res.data
    },
  })
}

/** 文件区列表；与媒体分开缓存，切 tab 不会互相失效。 */
export function useFiles() {
  return useQuery<ImageAsset[]>({
    queryKey: filesQueryKey,
    queryFn: async () => {
      const res = await getFiles()
      if (!res.success || !res.data) {
        throw new Error(res.message || i18next.t('Failed to load files'))
      }
      return res.data
    },
  })
}

function useInvalidateImages() {
  const queryClient = useQueryClient()
  return {
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: imagesQueryKey })
    },
  }
}

function useInvalidateFiles() {
  const queryClient = useQueryClient()
  return {
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: filesQueryKey })
    },
  }
}

export function useUploadImage() {
  const invalidate = useInvalidateImages()

  return useMutation({
    mutationFn: (file: File) => uploadImage(file),
    onSuccess: (res) => {
      if (res.success) {
        toast.success(i18next.t('File uploaded'))
        invalidate.onSuccess()
      }
    },
    onError: (error: Error) => {
      toast.error(error.message || i18next.t('Failed to upload file'))
    },
  })
}

export function useDeleteImage() {
  const invalidate = useInvalidateImages()

  return useMutation({
    mutationFn: (id: number) => deleteImage(id),
    onSuccess: (res) => {
      if (res.success) {
        toast.success(i18next.t('File deleted'))
        invalidate.onSuccess()
      }
    },
    onError: (error: Error) => {
      toast.error(error.message || i18next.t('Failed to delete file'))
    },
  })
}

export function useUploadFile() {
  const invalidate = useInvalidateFiles()

  return useMutation({
    mutationFn: (file: File) => uploadFile(file),
    onSuccess: (res) => {
      if (res.success) {
        toast.success(i18next.t('File uploaded'))
        invalidate.onSuccess()
      }
    },
    onError: (error: Error) => {
      toast.error(error.message || i18next.t('Failed to upload file'))
    },
  })
}

export function useDeleteFile() {
  const invalidate = useInvalidateFiles()

  return useMutation({
    mutationFn: (id: number) => deleteFile(id),
    onSuccess: (res) => {
      if (res.success) {
        toast.success(i18next.t('File deleted'))
        invalidate.onSuccess()
      }
    },
    onError: (error: Error) => {
      toast.error(error.message || i18next.t('Failed to delete file'))
    },
  })
}

export function useDownloadFile() {
  return useMutation({
    mutationFn: (file: ImageAsset) => downloadFile(file),
    onError: (error: Error) => {
      toast.error(error.message || i18next.t('Failed to download file'))
    },
  })
}
