// Optional artwork build. Run from the repository root with playwright-core and Chromium.
const { chromium } = require("playwright-core");
const fs = require("node:fs");
(async () => {
  const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN });
  try {
    const page = await browser.newPage({
      viewport: { width: 1440, height: 410 },
      deviceScaleFactor: 1,
    });
    const path = fs.readFileSync("internal/maprender/assets/world.path", "utf8").trim();
    const mark = fs.readFileSync("internal/server/assets/mark.svg", "utf8");
    const atlas = await page.evaluate((path) => {
      const cv = document.createElement("canvas");
      cv.width = 1275;
      cv.height = 645;
      const ctx = cv.getContext("2d");
      ctx.scale(1.5, 1.5);
      ctx.translate(0, 53);
      const p = new Path2D(path);
      const col = ctx.createLinearGradient(0, 0, 820, 300);
      col.addColorStop(0, "#797dff");
      col.addColorStop(0.55, "#958fff");
      col.addColorStop(1, "#87a9ff");
      ctx.fillStyle = col;
      for (let x = 0; x < 1000; x += 5.5)
        for (let y = 0; y < 417; y += 5.5) {
          if (!ctx.isPointInPath(p, 1.5 * x, 1.5 * (y + 53), "evenodd")) continue;
          ctx.beginPath();
          ctx.arc(x * 0.85, y * 0.85, 1.56, 0, 7);
          ctx.fill();
        }
      const xy = (long, lat) => [((long + 180) * 850) / 360, ((90 - lat) * 850) / 360];
      const pins = [
        [-122, 37],
        [-73, 41],
        [-46, -23],
        [2, 49],
        [13, 52],
        [116, 40],
        [139, 36],
        [103, 1],
        [151, -33],
        [78, 22],
        [18, -33],
        [36, 36],
        [-100, 20],
        [-0.13, 51],
      ];
      const arcs = [
        [0, 3, 86],
        [1, 2, 50],
        [3, 5, 76],
        [5, 7, 30],
        [7, 8, 33],
        [11, 7, 35],
        [9, 10, 47],
        [6, 8, 50],
      ];
      for (const [i, j, l] of arcs) {
        let [x, y] = xy(...pins[i]),
          [u, v] = xy(...pins[j]);
        ctx.beginPath();
        ctx.moveTo(x, y);
        ctx.quadraticCurveTo((x + u) * 0.5 + (y - v) * 0.35, Math.min(y, v) - l, u, v);
        ctx.strokeStyle = "#bdc7ffac";
        ctx.lineWidth = 1;
        ctx.stroke();
      }
      for (const [i, c] of pins.entries()) {
        let [x, y] = xy(...c);
        const fill = [0, 3, 5, 7, 2].includes(i) ? "#ffd079" : "#fff";
        for (const [r, a] of [
          [19, 0.09],
          [11, 0.2],
          [5, 1],
        ]) {
          ctx.fillStyle = fill;
          ctx.globalAlpha = a;
          ctx.beginPath();
          ctx.arc(x, y, r, 0, 7);
          ctx.fill();
        }
        ctx.fillStyle = "#2f3aa0";
        ctx.beginPath();
        ctx.arc(x, y, 2, 0, 7);
        ctx.fill();
      }
      return cv.toDataURL("image/webp", 0.91).split(",")[1];
    }, path);
    fs.writeFileSync("internal/server/assets/atlas.webp", Buffer.from(atlas, "base64"));
    await page.setContent(`<style>
*{box-sizing:border-box}body{margin:0;background:radial-gradient(ellipse at 73% 64%,#242860 0%,transparent 62%),radial-gradient(ellipse at 12% -5%,#252056,transparent 55%),#0c1028;color:white;font-family:Arial,sans-serif}
.grid{position:absolute;inset:0;background:linear-gradient(to right,#a8b6ff10 1px, transparent 1px),linear-gradient(to bottom,#a8b6ff10 1px, transparent 1px);background-size:48px 48px;mask-image:linear-gradient(90deg,transparent,#000 52%)}
img{position:absolute;right:30px;top:16px;width:785px}
div.title{position:absolute;left:78px;top:91px;display:flex;align-items:center;gap:23px;font-size:76px;font-weight:700;letter-spacing:-4px}svg{width:82px}
p{position:absolute;left:82px;top:195px;margin:0;font-size:31px;font-weight:400;color:#dfdffc;letter-spacing:-.75px}
footer{position:absolute;top:286px;left:83px;font:600 16px monospace;letter-spacing:2.3px;display:flex;align-items:center;gap:15px;color:#aab5e8}
i{display:block;width:8px;height:8px;background:#ffd079;border-radius:50%;box-shadow:0 0 0 6px #ffd07915}
</style><div class="grid"></div><img src="data:image/webp;base64,${atlas}"><div class="title">${mark}VisitorTrace</div><p>Self-hosted visitor maps &amp; analytics</p><footer><i></i> GO &nbsp; / &nbsp; SQLITE &nbsp; / &nbsp; ONE BINARY</footer>`);
    await page.screenshot({ path: "docs/images/banner.png", scale: "css" });
  } finally {
    await browser.close();
  }
})();
