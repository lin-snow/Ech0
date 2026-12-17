# 真机样本

`TestSamples` 读取 `manifest.json`，逐个跑 `Analyze`，并核对视频窗口。样本是真实文件，
用来覆盖合成 fixture 造不出来的东西：iPhone 的 MakerNote、没有 `ftyp` 的 QuickTime
`moov`、Pixel 7+ 把 `Primary:Length` 写成 0 的 `Container:Directory`、三星 SEF
目录和 `mpvd` 的两种封装。

| 文件 | 来源 | 覆盖的格式 |
|---|---|---|
| `apple/IMG_4767.HEIC` + `.MOV` | 仓库作者拍摄（iOS 17，iPhone） | Apple 双文件配对、MakerNote 里的 Content Identifier |
| `google/pixel-8a.jpg` | immich test-assets, `formats/motionphoto/pixel-8a.jpg` | Google v2，`Primary:Length=0`，Ultra HDR + 末尾视频 |
| `samsung/samsung-one-ui-5.jpg` | immich test-assets, `formats/motionphoto/samsung-one-ui-5.jpg` | Samsung SEF tag + XMP 目录 |
| `samsung/samsung-one-ui-6.heic` | immich test-assets, `formats/motionphoto/samsung-one-ui-6.heic` | Samsung `mpvd`（mpv3）+ 末尾 SEF 目录 |
| `xiaomi/hyperos-4.jpg` | 仓库作者提供（Xiaomi HyperOS 4 导出） | Google V2 目录，`Primary` 无 `Length`，末尾 MP4 精确到 EOF；静止图还带 MPF 与水印子图 |

来源仓库固定到提交 `immich-app/test-assets@ee92ed3e9e209a07a8a6ed5e7f78e58f73f04034`，
文件地址形如
`https://raw.githubusercontent.com/immich-app/test-assets/ee92ed3e9e209a07a8a6ed5e7f78e58f73f04034/formats/motionphoto/<name>`。
该仓库与本仓库同为 AGPL-3.0；Apple 两张、Xiaomi 一张是本仓库作者自己拍的。


`manifest.json` 里的 `sha256` 固定了测出窗口的那份字节：样本被替换或截断时测试会先
报哈希不符，而不是拿错的期望值去比对。

没有公开授权样本的格式（例如三星 S20 那类“versionless SEF trailer”HEIC，以及
OPPO、vivo 的真机照片）只用合成 fixture 覆盖，见 `analyze_test.go` 的
`samsung heic sef trailer` 用例。
