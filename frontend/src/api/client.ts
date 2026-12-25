import axios, { isAxiosError } from 'axios'

export const API_URL = import.meta.env.VITE_API_URL

export const api = axios.create({
  baseURL: API_URL,
  withCredentials: true,
})

/** The message the API sent with an error, or the fallback when there is none. */
export function apiErrorMessage(error: unknown, fallback: string): string {
  if (isAxiosError<{ error?: string }>(error)) {
    return error.response?.data?.error ?? fallback
  }
  return fallback
}
