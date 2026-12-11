ARG BASE_IMAGE=docker.io/library/python:3.15.3-alpine3.24@sha256:315e3e6a49546e67c43efebfa20a946677288ac700f2361a1726d04ed202a18c
FROM ${BASE_IMAGE}

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY app.py .

# Set the FLASK_APP environment variable
ENV FLASK_APP=app.py

CMD ["flask", "run", "--host=0.0.0.0", "--port=8080"]
