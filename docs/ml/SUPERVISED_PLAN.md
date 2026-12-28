# Supervised ML Plan (ML-RUN-001)

- Keep isoforest-v1 as the unsupervised anomaly baseline.
- Separate Task 1 (HTTP request classification) and Task 2 (behavioral traffic classification).
- Compare Logistic Regression, Random Forest, Extra Trees, and Linear SVM using group-aware splits.
- Deploy supervised models in SHADOW mode first; never invent evaluation metrics.
