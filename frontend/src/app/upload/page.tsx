'use client'

import { useState, useRef } from 'react'
import Link from 'next/link'
import { uploadReport } from '@/lib/api'
import Navbar from '@/components/Navbar'

const CURRENT_YEAR = new Date().getFullYear()

const ACCEPTED_TYPES = [
  'application/pdf',
  'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
  'image/png',
  'image/jpeg',
]

type FieldErrors = {
  file?: string
  subject?: string
  year?: string
}

export default function UploadPage() {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [subject, setSubject] = useState('')
  const [year, setYear] = useState<number>(CURRENT_YEAR)
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({})
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [successMessage, setSuccessMessage] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)

  function validate(): FieldErrors {
    const errors: FieldErrors = {}

    if (!file) {
      errors.file = 'ファイルを選択してください'
    } else if (!ACCEPTED_TYPES.includes(file.type)) {
      errors.file = 'PDF、docx、PNG、JPG のいずれかのファイルを選択してください'
    } else if (file.size > 50 * 1024 * 1024) {
      errors.file = 'ファイルサイズは 50MB 以下にしてください'
    }

    if (!subject.trim()) {
      errors.subject = '科目名を入力してください'
    } else if (subject.length > 100) {
      errors.subject = '科目名は 100 文字以内で入力してください'
    }

    if (!Number.isInteger(year) || year < 1900 || year > 2100) {
      errors.year = '年度は 1900〜2100 の整数で入力してください'
    }

    return errors
  }

  function resetForm() {
    setFile(null)
    setSubject('')
    setYear(CURRENT_YEAR)
    setFieldErrors({})
    setSubmitError(null)
    if (fileInputRef.current) {
      fileInputRef.current.value = ''
    }
  }

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setSubmitError(null)
    setSuccessMessage(null)

    const errors = validate()
    setFieldErrors(errors)
    if (Object.keys(errors).length > 0) return

    setLoading(true)
    try {
      await uploadReport(file!, subject.trim(), year)
      setSuccessMessage('レポートをアップロードしました')
      resetForm()
    } catch (err: unknown) {
      if (err instanceof Error) {
        setSubmitError(err.message)
      } else {
        setSubmitError('アップロードに失敗しました')
      }
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen bg-gray-50">
      <Navbar />
      <div className="max-w-lg mx-auto py-12 px-4">
        <div className="mb-6">
          <Link
            href="/"
            className="text-blue-600 hover:text-blue-800 text-sm font-medium"
          >
            ← レポート一覧に戻る
          </Link>
        </div>

        <div className="bg-white rounded-2xl shadow-sm border border-gray-200 p-8">
          <h1 className="text-2xl font-bold text-gray-900 mb-8">レポートをアップロード</h1>

          {successMessage && (
            <div className="mb-6 rounded-lg bg-green-50 border border-green-200 p-4 text-green-800 text-sm">
              {successMessage}
            </div>
          )}

          {submitError && (
            <div className="mb-6 rounded-lg bg-red-50 border border-red-200 p-4 text-red-800 text-sm">
              {submitError}
            </div>
          )}

          <form onSubmit={handleSubmit} noValidate className="space-y-6">
            {/* File input */}
            <div>
              <label
                htmlFor="file"
                className="block text-sm font-medium text-gray-700 mb-1"
              >
                ファイル
              </label>
              <input
                id="file"
                ref={fileInputRef}
                type="file"
                accept=".pdf,.docx,.png,.jpg,.jpeg"
                onChange={(e) => {
                  setFile(e.target.files?.[0] ?? null)
                  setFieldErrors((prev) => ({ ...prev, file: undefined }))
                }}
                className="block w-full text-sm text-gray-700 file:mr-4 file:py-2 file:px-4 file:rounded-lg file:border-0 file:text-sm file:font-medium file:bg-blue-50 file:text-blue-700 hover:file:bg-blue-100 cursor-pointer"
              />
              {fieldErrors.file && (
                <p className="mt-1 text-xs text-red-600">{fieldErrors.file}</p>
              )}
              <p className="mt-1 text-xs text-gray-500">
                PDF、docx、PNG、JPG（最大 50MB）
              </p>
            </div>

            {/* Subject input */}
            <div>
              <label
                htmlFor="subject"
                className="block text-sm font-medium text-gray-700 mb-1"
              >
                科目名
              </label>
              <input
                id="subject"
                type="text"
                maxLength={100}
                value={subject}
                onChange={(e) => {
                  setSubject(e.target.value)
                  setFieldErrors((prev) => ({ ...prev, subject: undefined }))
                }}
                placeholder="例：情報工学概論"
                className="block w-full rounded-lg border border-gray-300 px-3 py-2 text-sm text-gray-900 placeholder-gray-400 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent"
              />
              {fieldErrors.subject && (
                <p className="mt-1 text-xs text-red-600">{fieldErrors.subject}</p>
              )}
            </div>

            {/* Year input */}
            <div>
              <label
                htmlFor="year"
                className="block text-sm font-medium text-gray-700 mb-1"
              >
                年度
              </label>
              <input
                id="year"
                type="number"
                min={1900}
                max={2100}
                value={year}
                onChange={(e) => {
                  setYear(Number(e.target.value))
                  setFieldErrors((prev) => ({ ...prev, year: undefined }))
                }}
                className="block w-full rounded-lg border border-gray-300 px-3 py-2 text-sm text-gray-900 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent"
              />
              {fieldErrors.year && (
                <p className="mt-1 text-xs text-red-600">{fieldErrors.year}</p>
              )}
            </div>

            {/* Submit button */}
            <button
              type="submit"
              disabled={loading}
              className="w-full rounded-lg bg-blue-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-blue-700 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:ring-offset-2 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            >
              {loading ? 'アップロード中...' : 'アップロード'}
            </button>
          </form>
        </div>
      </div>
    </div>
  )
}

