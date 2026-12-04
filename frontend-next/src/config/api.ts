/**
 * Base URL of the Go Fiber backend API.
 * Set NEXT_PUBLIC_API_URL (e.g. in .env.local) to point at another server.
 */
export const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8000/api'
