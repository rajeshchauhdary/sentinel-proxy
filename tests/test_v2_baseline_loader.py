from pathlib import Path
import pytest
from ml.evaluation.evaluate_baselines_v2 import load_records

def test_load_records_jsonl_bom_and_csv(tmp_path: Path):
    jsonl_path = tmp_path / "sample.jsonl"
    jsonl_path.write_text(
        "\ufeff"
        '{"method":"GET","path":"/health","tenant_id":"t1","canonical_label":"NORMAL"}\n'
        '{"method":"GET","path":"/.env","tenant_id":"t2","canonical_label":"OTHER_SUPPORTED_ATTACK"}\n',
        encoding="utf-8",
    )
    rows_jsonl = load_records(jsonl_path, group_key="tenant_id")
    assert len(rows_jsonl) == 2
    assert rows_jsonl[0]["group_id"] == "t1"

    csv_path = tmp_path / "sample.csv"
    csv_path.write_text(
        "method,path,tenant_id,canonical_label\nGET,/api/v1,t9,NORMAL\n",
        encoding="utf-8-sig",
    )
    rows_csv = load_records(csv_path, group_key="tenant_id")
    assert len(rows_csv) == 1
    assert rows_csv[0]["group_id"] == "t9"

    bad_path = tmp_path / "sample.parquet"
    bad_path.write_bytes(b"")
    with pytest.raises(ValueError):
        load_records(bad_path)
