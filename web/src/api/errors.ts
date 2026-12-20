import Axios from "axios";

export function requestError(error: unknown, fallback: string): string {
  if (Axios.isAxiosError(error)) {
    const message = error.response?.data?.error;
    if (typeof message === "string" && message) {
      return message;
    }
    if (error.message) {
      return error.message;
    }
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return fallback;
}
