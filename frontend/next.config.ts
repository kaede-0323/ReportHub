import type { NextConfig } from 'next'

const nextConfig: NextConfig = {
  // バックエンドAPIへのリバースプロキシ（開発時）
  async rewrites() {
    return [
      {
        source: '/api/:path*',
        destination: `${process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080'}/api/:path*`,
      },
    ]
  },
}

export default nextConfig
