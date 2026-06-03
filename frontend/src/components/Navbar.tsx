'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { logout } from '@/lib/api'

export default function Navbar() {
  const router = useRouter()

  const handleLogout = async () => {
    try {
      await logout()
    } finally {
      router.push('/')
    }
  }

  return (
    <nav className="bg-white border-b border-gray-200 px-6 py-3">
      <div className="max-w-5xl mx-auto flex items-center justify-between">
        <Link href="/" className="text-xl font-bold text-blue-600 hover:text-blue-800">
          ReportHub
        </Link>
        <div className="flex items-center gap-6">
          <Link href="/" className="text-gray-700 hover:text-blue-600 text-sm font-medium">
            レポート一覧
          </Link>
          <Link href="/upload" className="text-gray-700 hover:text-blue-600 text-sm font-medium">
            アップロード
          </Link>
          <button
            onClick={handleLogout}
            className="text-sm font-medium text-white bg-blue-600 hover:bg-blue-700 px-4 py-1.5 rounded"
          >
            ログアウト
          </button>
        </div>
      </div>
    </nav>
  )
}
