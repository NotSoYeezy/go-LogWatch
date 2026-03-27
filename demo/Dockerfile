FROM python:3.12-alpine
WORKDIR /app

# Install SDK dependency
RUN pip install --no-cache-dir requests

# Copy SDK (build context is the repo root)
COPY sdk/python /sdk/python

# Copy demo entrypoint
COPY demo/main.py .

ENTRYPOINT ["python", "main.py"]
