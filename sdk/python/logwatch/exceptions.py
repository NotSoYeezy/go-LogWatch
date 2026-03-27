class LogWatchError(Exception):
    """Base exception for all LogWatch SDK errors."""


class AuthError(LogWatchError):
    """Raised when authentication fails (wrong credentials, expired token, etc.)."""


class APIError(LogWatchError):
    """Raised when the API returns a non-2xx response."""

    def __init__(self, status_code: int, message: str, code: str = ""):
        self.status_code = status_code
        self.message = message
        self.code = code
        super().__init__(f"[{status_code}] {message}")


class DegradedError(APIError):
    """Raised when LogWatch is running in degraded mode (ClickHouse unavailable)."""


class ConnectionError(LogWatchError):
    """Raised when the SDK cannot reach the LogWatch server."""
