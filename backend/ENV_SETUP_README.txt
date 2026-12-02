# To use environment variables from .env.production with a Go binary and systemd:
#
# 1. In your systemd service file, set the EnvironmentFile directive to point to the .env.production file.
#    Example:
#    EnvironmentFile=/path/to/your/project/backend/.env.production
#
# 2. For frontend multipage hosting through the backend, set:
#    FRONTEND_DIST_DIR=/path/to/your/project/frontend/dist
#
# 3. To keep backend private behind nginx, set:
#    LISTEN_ADDR=127.0.0.1:8080
#
# 4. To restrict browser access to your frontend domain, set:
#    CORS_ALLOWED_ORIGINS=https://mandate.mascofinance.co.tz
#
# 5. Make sure the .env.production file is readable by the user running the service.
#
# 6. Remove any .env.example files to avoid confusion.
#
# If you want me to review or update your systemd service file, please share it here.