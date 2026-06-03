import type { Metadata } from 'next'
import './globals.css'

export const metadata: Metadata = {
  title: 'ReportHub',
  description: '学校のレポートを共有するサービス',
}

export default function RootLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return (
    <html lang="ja">
      <body className="min-h-screen bg-gray-50">
        {children}
      </body>
    </html>
  )
}
