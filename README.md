# Charlotte

Charlotte 讓客服用畫面錯誤碼和發生時間受理案件，並讓工程師沿同一份調查紀錄查看候選、事件時間線和事發版本。調查流程可離線重播，模型分析由站點選擇啟用。

在 macOS 或 Linux 使用 Python 3.10 以上，從 Charlotte 專案根目錄執行。事發版本解析使用本機的 Dogstack checkout。

```sh
export PYTHONPATH="$PWD/../dogstack${PYTHONPATH:+:$PYTHONPATH}"
python3 -B -m charlotte replay all
python3 -B -m charlotte replay C6 --view support
python3 -B -m unittest discover -s tests -v
```

`replay` 可選 `C1` 至 `C6` 或 `all`。公開資料均為合成資料。接上部署端設定後，以 `investigate` 受理、篩選或重試同一案件，再以 `report` 依目前權限讀取修訂。[操作與站點設定](docs/guides/incident-workflow.md)

試點 Workspace 會在保存確定性時間線時建立背景工作。原使用者可透過 `advance` 送件與追蹤。C7–C9 使用測試替身重播。[Corgi 背景調查與試點](docs/guides/background-investigation.md)
