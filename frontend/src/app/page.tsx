'use client'

import { useCallback, useEffect, useState } from 'react'
import { deleteReport, getMe, listReports, type ListReportsResponse } from '@/lib/api'
import Navbar from '@/components/Navbar'
import SearchForm from '@/components/SearchForm'
import ReportList from '@/components/ReportList'
import Pagination from '@/components/Pagination'

const PAGE_SIZE = 20

export default function HomePage() {
  const [data, setData] = useState<ListReportsResponse | null>(null)
  const [page, setPage] = useState(1)
  const [subject, setSubject] = useState('')
  const [year, setYear] = useState<number | undefined>(undefined)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [deleteError, setDeleteError] = useState<string | null>(null)
  const [currentUserId, setCurrentUserId] = useState<number | undefined>(undefined)
  const [isAdmin, setIsAdmin] = useState(false)

  const fetchReports = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const result = await listReports({ subject, year, page, limit: PAGE_SIZE })
      setData(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'データの取得に失敗しました')
    } finally {
      setLoading(false)
    }
  }, [subject, year, page])

  useEffect(() => {
    getMe().then((me) => {
      setCurrentUserId(me.id)
      setIsAdmin(me.is_admin)
    }).catch(() => {})
  }, [])

  useEffect(() => {
    fetchReports()
  }, [fetchReports])

  const handleSearch = (newSubject: string, newYear: number | undefined) => {
    setSubject(newSubject)
    setYear(newYear)
    setPage(1)
  }

  const handleDelete = async (id: number) => {
    setDeleteError(null)
    try {
      await deleteReport(id)
      fetchReports()
    } catch (err) {
      setDeleteError(err instanceof Error ? err.message : '削除に失敗しました')
    }
  }

  const handlePageChange = (newPage: number) => {
    setPage(newPage)
  }

  return (
    <div className="min-h-screen bg-gray-50">
      <Navbar />
      <main className="max-w-6xl mx-auto px-4 py-8">
        <h1 className="text-2xl font-bold text-gray-800 mb-6">レポート一覧</h1>

        <div className="mb-6">
          <SearchForm onSearch={handleSearch} />
        </div>

        {deleteError && (
          <div className="mb-4 text-sm text-red-600 bg-red-50 border border-red-200 rounded-lg px-4 py-2">
            {deleteError}
          </div>
        )}

        {loading ? (
          <div className="text-center py-12 text-gray-500">読み込み中...</div>
        ) : error ? (
          <div className="text-sm text-red-600 bg-red-50 border border-red-200 rounded-lg px-4 py-3">
            {error}
          </div>
        ) : data ? (
          <>
            <div className="mb-2 text-sm text-gray-500">
              全 {data.total} 件
            </div>
            <ReportList
              reports={data.reports}
              currentUserId={currentUserId}
              isAdmin={isAdmin}
              onDelete={handleDelete}
            />
            {data.total_pages > 1 && (
              <div className="mt-6">
                <Pagination
                  currentPage={page}
                  totalPages={data.total_pages}
                  onPageChange={handlePageChange}
                />
              </div>
            )}
          </>
        ) : null}
      </main>
    </div>
  )
}
