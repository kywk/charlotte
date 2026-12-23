# 由服務建置索引，Charlotte 依事發版本取證

服務的 CI/CD 沿用 Bloodhound 提供的腳本產製 CodeGraph 與 Dogstack 快照，缺少錯誤碼及拋錯位置等證據時在 Bloodhound 補強。Charlotte 初期透過獨立轉接器使用 Dogstack Python client，在授權範圍內依部署歷程鎖定事發版本，再檢索知識並核對同版程式證據。這讓調查可獨立於 Bloodhound 網站運作，也能避免回滾後誤用最新程式解釋舊事件。
