import axios, { isAxiosError } from 'axios'

export const API_URL = import.meta.env.VITE_API_URL

export const api = axios.create({
  baseURL: API_URL,
  withCredentials: true,
})

let onSessionEnded: (() => void) | null = null

/** Sets what happens when the API answers that there is no valid session. */
export function setSessionEndedHandler(handler: (() => void) | null) {
  onSessionEnded = handler
}

api.interceptors.response.use(undefined, (error: unknown) => {
  // A wrong password is a 401 too, but it does not end a session.
  if (
    isAxiosError(error) &&
    error.response?.status === 401 &&
    error.config?.url !== '/auth/login'
  ) {
    onSessionEnded?.()
  }
  return Promise.reject(error)
})

/** The message the API sent with an error, or the fallback when there is none. */
export function apiErrorMessage(error: unknown, fallback: string): string {
  if (isAxiosError<{ error?: string }>(error)) {
    return error.response?.data?.error ?? fallback
  }
  return fallback
}
