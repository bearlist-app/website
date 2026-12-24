import React, { useState } from "react";
import { CloudUpload, FileCheck2 } from "lucide-react";

type Props = {
  request: (action: string, data: unknown) => Promise<any>;
  onBusy: (value: boolean) => void;
  onSaved: () => void;
  onCancel: () => void;
};
const chunkSize = 512 * 1024;
const platforms: Record<string, string> = {
  "windows-amd64.msi": "windows-amd64",
  "windows-amd64.msix": "windows-amd64-msix",
  "macos-arm64.pkg": "darwin-arm64",
  "macos-amd64.pkg": "darwin-amd64",
  "linux-amd64.deb": "linux-amd64",
  "linux-arm64.deb": "linux-arm64",
  "android.apk": "android",
};
const labels: Record<string, string> = {
  "windows-amd64": "Windows x64 · MSI",
  "windows-amd64-msix": "Windows x64 · MSIX",
  "darwin-amd64": "macOS Intel x64",
  "darwin-arm64": "macOS Apple 芯片 ARM64",
  "linux-amd64": "Linux x64",
  "linux-arm64": "Linux ARM64",
  android: "Android",
  ios: "iOS",
};
export const platformLabel = (id: string) => labels[id] ?? id;
function lines(s: string) {
  return s
    .split("\n")
    .map((x) => x.trim())
    .filter(Boolean);
}
function base64(bytes: Uint8Array) {
  let s = "";
  for (let n = 0; n < bytes.length; n += 8192)
    s += String.fromCharCode(...bytes.subarray(n, n + 8192));
  return btoa(s);
}
function identify(file: File) {
  const m = /^BearList-(\d+\.\d+\.\d+)-(.+)$/.exec(file.name);
  if (!m || !Object.hasOwn(platforms, m[2]))
    throw Error(
      "请保留构建时的安装包名称，例如 BearList-2.2.1-windows-amd64.msi",
    );
  return { platform: platforms[m[2]], version: m[1] };
}
async function readJSON(file: File) {
  if (file.size > 1024 * 1024)
    throw Error(file.name + " 超过 1 MiB，请核对清单");
  try {
    return JSON.parse(await file.text());
  } catch {
    throw Error(file.name + " 格式有误");
  }
}

export default function ReleaseUpload({
  request,
  onBusy,
  onSaved,
  onCancel,
}: Props) {
  const [files, choose] = useState<File[]>([]);
  const [version, setVersion] = useState("");
  const [build, setBuild] = useState("");
  const [error, fail] = useState("");
  const [status, report] = useState("");
  const [percent, progress] = useState(0);
  const packages = files.filter((f) => !f.name.endsWith(".json"));

  const targets = packages.flatMap((f) => {
    try {
      return [identify(f).platform];
    } catch {
      return [];
    }
  });
  async function select(input: File[]) {
    choose(input);
    fail("");
    setVersion("");
    setBuild("");
    if (!input.length) return;
    onBusy(true);
    try {
      const pkg = input.find((f) => !f.name.endsWith(".json"));
      if (!pkg) throw Error("请选择安装包和对应的签名清单");
      setVersion(identify(pkg).version);
      const manifest = input.find((f) => f.name === "clients.json");
      if (manifest)
        setBuild(String((await readJSON(manifest)).buildNumber ?? ""));
    } catch (e) {
      fail((e as Error).message);
    } finally {
      onBusy(false);
    }
  }
  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    const value = (name: string) => String(data.get(name) ?? "").trim();
    const notes = {
      Title: value("title"),
      Version: version.trim(),
      Build: Number(build),
      Changes: lines(value("changes")),
      Features: lines(value("features")),
      Compatibility: value("compat"),
    };
    fail("");
    progress(0);
    onBusy(true);
    try {
      if (!notes.Title || !notes.Changes.length || !notes.Features.length)
        throw Error("请填写标题、更新内容和完整功能清单");
      if (
        !packages.length ||
        packages.length > 7 ||
        new Set(files.map((f) => f.name)).size !== files.length
      )
        throw Error("请选择安装包，每个平台限一个，文件名不可重复");
      const items = [];
      const manifest = files.find((f) => f.name === "clients.json");
      const config = manifest ? await readJSON(manifest) : null;
      if (
        manifest &&
        (config?.version !== notes.Version ||
          config?.buildNumber !== notes.Build)
      )
        throw Error("版本号或构建号与 clients.json 不一致");
      for (const file of packages) {
        const { platform, version: v } = identify(file);
        if (v !== notes.Version)
          throw Error("版本号与 " + file.name + " 不一致");
        if (file.size < 1 || file.size > 256 * 1024 * 1024)
          throw Error("安装包不能为空或超过 256 MiB");
        const sig = files.find((f) => f.name === platform + ".json");
        if (platform !== "android" && !sig)
          throw Error("缺少 " + platform + ".json，请与安装包一起选择");
        report("正在校验 " + file.name);
        const bytes = new Uint8Array(
          await crypto.subtle.digest("SHA-256", await file.arrayBuffer()),
        );
        const hash = Array.from(bytes, (x) =>
          x.toString(16).padStart(2, "0"),
        ).join("");
        if (
          manifest &&
          !config.files?.some(
            (f: { name: string; sha256: string }) =>
              f.name === file.name && f.sha256 === hash,
          )
        )
          throw Error(file.name + " 与构建清单不一致");
        const signed = platform === "android" ? null : await readJSON(sig!);
        if (
          signed &&
          (signed.Version !== v ||
            signed.Platform !== platform ||
            signed.SHA256 !== hash)
        )
          throw Error(file.name + " 与签名清单不匹配");
        items.push({
          ...notes,
          Changes: value(platform + "-changes")
            ? lines(value(platform + "-changes"))
            : notes.Changes,
          Features: value(platform + "-features")
            ? lines(value(platform + "-features"))
            : notes.Features,
          Compatibility: value(platform + "-compat") || notes.Compatibility,
          Platform: platform,
          Name: file.name,
          Size: file.size,
          Hash: hash,
          Signed: signed,
        });
      }
      const job = await request("release-prepare", items);
      if (!job) return;
      if (job.State === "published") throw Error("该批次已发布");
      if (job.State !== "draft") {
        if (
          job.State !== "uploading" ||
          job.UploadMode !== "website-v1" ||
          job.Files.length !== packages.length
        )
          throw Error("上传任务异常，请刷新后重试");
        const total = packages.reduce((s, f) => s + f.size, 0);
        let done = 0;
        for (const file of packages) {
          const entry = job.Files.find(
            (f: { Item: { Name: string } }) => f.Item.Name === file.name,
          );
          if (!entry || entry.URL) throw Error("上传文件不匹配");
          report("正在上传 " + file.name);
          for (let offset = 0; offset < file.size; offset += chunkSize) {
            const bytes = new Uint8Array(
              await file.slice(offset, offset + chunkSize).arrayBuffer(),
            );
            const ack = await request("release-upload", {
              ID: job.ID,
              File: entry.ID,
              Offset: offset,
              Data: base64(bytes),
            });
            if (ack?.next !== offset + bytes.length)
              throw Error("上传中断，请重新提交");
            done += bytes.length;
            progress(Math.floor((done * 100) / total));
          }
        }
        report("官网正在校验并保存安装包");
        const saved = await request("release-commit", {
          ID: job.ID,
          Draft: true,
        });
        if (saved?.State !== "draft") throw Error("保存未确认，请刷新发布任务");
      }
      onSaved();
    } catch (err) {
      fail((err as Error).message);
    } finally {
      onBusy(false);
      report("");
    }
  }
  return (
    <form
      className="editor release-upload"
      onSubmit={submit}
      onChange={() => fail("")}
    >
      <h2>
        <CloudUpload /> 上传新版本
      </h2>
      <p>
        同一批次使用一个版本号。各平台可分别填写更新内容，审核后一次发布全部平台。
      </p>
      <label className="package-input">
        安装包与签名清单
        <input
          type="file"
          multiple
          required
          accept=".msi,.msix,.pkg,.deb,.apk,.json"
          onChange={(e) => select(Array.from(e.target.files ?? []))}
        />
      </label>
      <small>
        桌面端请选择 MSI、MSIX、PKG 或 DEB 和对应的平台签名 JSON（如
        windows-amd64.json）。MSIX 无论是否有 Windows 签名，都需另选 windows-amd64-msix.json。安卓请选择已签名 APK。可同时选择 clients.json
        自动填写构建号。单包不超过 256 MiB。
      </small>
      {packages.map((f, i) => (
        <div className="package-name" key={i}>
          <FileCheck2 size={17} />
          {platformLabel(
            Object.entries(platforms).find(([suffix]) =>
              f.name.endsWith("-" + suffix),
            )?.[1] ?? "未知平台",
          )}{" "}
          · {f.name} · {(f.size / 1048576).toFixed(1)} MiB
        </div>
      ))}
      <div className="formgrid">
        <label>
          版本号
          <input
            required
            pattern="[0-9]+\.[0-9]+\.[0-9]+"
            placeholder="例如 2.2.1"
            value={version}
            onChange={(e) => setVersion(e.target.value)}
          />
        </label>
        <label>
          构建号
          <input
            type="number"
            required
            min="1"
            max="2147483647"
            placeholder="例如 20201"
            value={build}
            onChange={(e) => setBuild(e.target.value)}
          />
        </label>
      </div>
      <label>
        版本标题
        <input name="title" required placeholder="例如 桌面端同步与更新优化" />
      </label>
      <div className="formgrid">
        <label>
          本次更新内容（每行一条）
          <textarea
            name="changes"
            required
            rows={4}
            placeholder={"新增桌面小组件\n优化跨设备同步速度"}
          />
        </label>
        <label>
          完整功能清单（每行一条）
          <textarea
            name="features"
            required
            rows={4}
            placeholder={"任务清单与日历\n多端同步与协作"}
          />
        </label>
      </div>
      <label>
        兼容性说明（可选）
        <input
          name="compat"
          placeholder="支持的系统版本、处理器架构及安装注意事项"
        />
      </label>
      {targets.length > 1 &&
        [...new Set(targets)].map((id) => (
          <details key={id} className="overrides">
            <summary>{platformLabel(id)} · 单独填写说明</summary>
            <small>留空的项目沿用上方通用说明。</small>
            <label>
              {platformLabel(id)} 更新内容
              <textarea name={id + "-changes"} placeholder="每行一条" />
            </label>
            <label>
              {platformLabel(id)} 功能清单
              <textarea name={id + "-features"} placeholder="每行一条" />
            </label>
            <label>
              {platformLabel(id)} 兼容性
              <input name={id + "-compat"} />
            </label>
          </details>
        ))}
      {error && <p role="alert">{error}</p>}
      {status && (
        <div role="status">
          {status} · {percent}%<progress max={100} value={percent} />
        </div>
      )}
      <button className="btn">上传并保存草稿</button>{" "}
      <button type="button" onClick={onCancel}>
        取消
      </button>
    </form>
  );
}
