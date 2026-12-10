# 成果驗收

[主規範](../AGENTS.md)

按 spec.md 的驗收情境重播，記錄輸入、實際輸出與缺口。整合驗收使用 [README 的 PostgreSQL 合成資料](../README.md)。
在 Charlotte 根目錄執行以下命令，實際測試須涵蓋 C1–C9 且略過數為零。

```sh
python3 -B -m fixtures.dogstack.seed --verify-cli python3 -B -m unittest discover -s tests -v
```
