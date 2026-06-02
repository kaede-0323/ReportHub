'use client'

import { Report, downloadReportUrl } from '@/lib/api'

interface ReportListProps {
  reports: Report[]
  currentUserId?: number
  isAdmin?: boolean
  onDelete: (id: number) => void
}

function formatDate(dateStr: string): string {
  const d = new Date(dateStr)
  const yyyy = d.getFullYear()
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  const dd = String(d.getDate()).padStart(2, '0')
  return `${yyyy}/${mm}/${dd}`
}

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

export default function ReportList({
  reports,
  currentUserId,
  isAdmin,
  onDelete,
}: ReportListProps) {
  if (reports.length === 0) {
    return (
      <div className="text-center py-12 text-gray-500">
        レポートがありません
      </div>
    )
  }

  const handleDelete = (id: number) => {
    if (window.confirm('削除しますか？')) {
      onDelete(id)
    }
  }

  return (
    <div className="overflow-x-auto">
      <table className="min-w-full divide-y divide-gray-200 bg-white rounded-lg shadow">
        <thead className="bg-gray-50">
          <tr>
            <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
              科目名
            </th>
            <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
              年度
            </th>
            <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
              ファイル名
            </th>
            <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
              ファイルサイズ
            </th>
            <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
              ダウンロード数
            </th>
            <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
              アップロード日
            </th>
            <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider">
              操作
            </th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-200">
          {reports.map((report) => {
            const canDelete = currentUserId === report.uploader_id || isAdmin
            return (
              <tr key={report.id} className="hover:bg-gray-50">
                <td className="px-4 py-3 text-sm text-gray-900">{report.subject}</td>
                <td className="px-4 py-3 text-sm text-gray-900">{report.year}</td>
                <td className="px-4 py-3 text-sm text-gray-900 max-w-xs truncate">
                  {report.original_filename}
                </td>
                <td className="px-4 py-3 text-sm text-gray-900">
                  {formatFileSize(report.file_size)}
                </td>
                <td className="px-4 py-3 text-sm text-gray-900">{report.download_count}</td>
                <td className="px-4 py-3 text-sm text-gray-900">{formatDate(report.created_at)}</td>
                <td className="px-4 py-3 text-sm flex gap-2">
                  <a
                    href={downloadReportUrl(report.id)}
                    download
                    className="inline-block bg-blue-600 text-white rounded px-3 py-1 text-xs font-medium hover:bg-blue-700"
                  >
                    ダウンロード
                  </a>
                  {canDelete && (
                    <button
                      type="button"
                      onClick={() => handleDelete(report.id)}
                      className="bg-red-600 text-white rounded px-3 py-1 text-xs font-medium hover:bg-red-700"
                    >
                      削除
                    </button>
                  )}
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
