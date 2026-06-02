'use client'

import { useState } from 'react'

interface SearchFormProps {
  onSearch: (subject: string, year: number | undefined) => void
}

export default function SearchForm({ onSearch }: SearchFormProps) {
  const [subject, setSubject] = useState('')
  const [year, setYear] = useState('')

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    const parsedYear = year !== '' ? Number(year) : undefined
    onSearch(subject, parsedYear)
  }

  const handleClear = () => {
    setSubject('')
    setYear('')
    onSearch('', undefined)
  }

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-4 p-4 bg-white rounded-lg shadow">
      <div className="flex flex-col gap-1">
        <label htmlFor="subject" className="text-sm font-medium text-gray-700">
          科目名
        </label>
        <input
          id="subject"
          type="text"
          value={subject}
          onChange={(e) => setSubject(e.target.value)}
          placeholder="例: 数学"
          className="border border-gray-300 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
        />
      </div>

      <div className="flex flex-col gap-1">
        <label htmlFor="year" className="text-sm font-medium text-gray-700">
          年度
        </label>
        <input
          id="year"
          type="number"
          value={year}
          onChange={(e) => setYear(e.target.value)}
          placeholder="例: 2024"
          min={1900}
          max={2100}
          className="border border-gray-300 rounded-md px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
        />
      </div>

      <div className="flex gap-2">
        <button
          type="submit"
          className="flex-1 bg-blue-600 text-white rounded-md px-4 py-2 text-sm font-medium hover:bg-blue-700 focus:outline-none focus:ring-2 focus:ring-blue-500"
        >
          検索
        </button>
        <button
          type="button"
          onClick={handleClear}
          className="flex-1 bg-gray-200 text-gray-700 rounded-md px-4 py-2 text-sm font-medium hover:bg-gray-300 focus:outline-none focus:ring-2 focus:ring-gray-400"
        >
          クリア
        </button>
      </div>
    </form>
  )
}
