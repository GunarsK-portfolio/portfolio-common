# handlers

Common HTTP handler utilities for Gin.

## Usage

```go
import "github.com/GunarsK-portfolio/portfolio-common/handlers"

// Error responses
handlers.RespondError(c, http.StatusBadRequest, "Invalid input")
handlers.LogAndRespondError(c, http.StatusInternalServerError, err, "Operation failed")
handlers.HandleRepositoryError(c, err, "Resource not found", "Database error")
// 404 not found, 409 "<column> already exists" on a duplicate, else 500

// Location header for created resources
handlers.SetLocationHeader(c, resourceID) // Sets Location: /current/path/{id}
```
