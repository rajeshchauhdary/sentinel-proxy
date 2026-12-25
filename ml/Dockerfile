FROM python:3.12-slim

WORKDIR /app

RUN pip install --no-cache-dir --root-user-action=ignore \
    'numpy<2.3' 'scikit-learn==1.9.0' 'joblib>=1.3,<1.6'

COPY ml/scorer_service.py /app/ml/scorer_service.py
COPY ml/models/isolation_forest.joblib /app/ml/models/isolation_forest.joblib
COPY ml/models/registry.json /app/ml/models/registry.json

EXPOSE 8002

CMD ["python3", "ml/scorer_service.py", "--host", "0.0.0.0", "--port", "8002", "--model", "ml/models/isolation_forest.joblib", "--version", "isoforest-v1"]
