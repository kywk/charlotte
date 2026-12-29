# 官網預覽語系切換的證據區塊狀態

- 基準：`a5e808f86d8f09beddcfadbf4a64375ca3d3d017`。
- 官網合成工作台切換語言會重繪內容；原生證據 `details` 每次固定展開。重繪前讀回展開狀態並寫回渲染模板，不清空既有通報草稿、角色、案件或定位圖狀態。未改動獨立 Live Demo、正式前端或 API。
- 瀏覽器回歸：`web/e2e/site-locale.spec.ts`；以合成值填寫通報理由但不送出，選清單與轉傳節點，收合證據，切換 EN／繁中及重選繁中後保留草稿、定位圖選擇與收合狀態；重新展開後切回 EN 保留展開狀態。原版在首次 EN→繁中的收合斷言失敗，修版 1/1 通過（Chromium 158）。
- `node --check site/app.js`、`node scripts/site/build.mjs --out .local/site` 通過。建置及後續瀏覽器回歸在隔離副本，官網 app.js SHA-256 一致；未驗部署、正式服務、其他瀏覽器或完整合成驗收矩陣。
- 下一步：確認 Pages 發布後官網的相同回歸；既有 CH-43 私有試點與發布門檻不變。

## 合併新版 Demo 預覽

上述紀錄保留舊版驗證結果。新版沿用同一個 iframe，切換語系只更新預覽設定，不重建定位圖或重新導頁。新版以新增報案的描述草稿驗證未送出內容的保留。

在隔離副本的 `web/` 執行 `PLAYWRIGHT_CHROMIUM_CHANNEL=chrome npm run e2e -- site-locale.spec.ts`，預設在 Playwright 測試輸出目錄組裝官網與 Demo。也可設定 `CHARLOTTE_SITE_DIR=../_site` 重用已組裝的目錄。兩種入口各通過 1/1。英語、繁中雙向切換與重按皆保留轉傳節點、證據引用及展開或收合狀態、待回覆篩選與案件、客服角色及報案草稿。型別檢查與四種寬度的官網檢查通過，Pages 發布後仍待複驗。
