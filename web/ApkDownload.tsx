import React, { useRef, useState } from "react";
import {
  ArrowUpRight,
  Check,
  Copy,
  Download,
  QrCode,
  Smartphone,
  X,
} from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
import type { Row } from "./main";
import "./apk.css";

export const wechat =
  /MicroMessenger/i.test(navigator.userAgent) || "WeixinJSBridge" in window;
export const apkPage = (row: Row) =>
  "/download?apk=" + encodeURIComponent(row.ID);
const shareUrl = (row: Row) => location.origin + apkPage(row);

function CopyLink({ row }: { row: Row }) {
  const [status, set] = useState<"ready" | "copied" | "manual">("ready");
  async function copy() {
    try {
      await navigator.clipboard.writeText(shareUrl(row));
      set("copied");
    } catch {
      set("manual");
    }
  }
  return (
    <div className="apk-copy" aria-live="polite">
      {status === "manual" ? (
        <label>
          长按或选中下方链接复制
          <input
            readOnly
            value={shareUrl(row)}
            onFocus={(e) => e.target.select()}
          />
        </label>
      ) : (
        <button onClick={copy}>
          {status === "copied" ? (
            <>
              <Check />
              链接已复制
            </>
          ) : (
            <>
              <Copy />
              复制下载页链接
            </>
          )}
        </button>
      )}
    </div>
  );
}

export function ScanApk({ row }: { row: Row }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [open, show] = useState(false);
  return (
    <>
      <button
        className="apk-scan"
        aria-haspopup="dialog"
        onClick={() => {
          show(true);
          dialog.current?.showModal();
        }}
      >
        <QrCode />
        扫码下载
      </button>
      <dialog
        ref={dialog}
        className="apk-dialog"
        aria-labelledby="apk-heading"
        onClose={() => show(false)}
        onClick={(e) => {
          if (e.target === e.currentTarget) dialog.current?.close();
        }}
      >
        <div>
          <button
            className="apk-close"
            aria-label="关闭"
            onClick={() => dialog.current?.close()}
          >
            <X />
          </button>
          <h2 id="apk-heading">用安卓手机扫码下载</h2>
          <p>小熊日程 · Android v{row.Version}</p>
          {open && (
            <>
              <QRCodeSVG
                value={shareUrl(row)}
                size={224}
                level="M"
                marginSize={4}
                title="小熊日程 Android 下载页二维码"
                fgColor="#10203c"
              />
              <p>使用微信扫码时，请在浏览器中打开。</p>
              <CopyLink row={row} />
            </>
          )}
        </div>
      </dialog>
    </>
  );
}

export function ApkPage({ row, os }: { row?: Row; os: string }) {
  if (!row)
    return (
      <main className="apk-page">
        <h1>此安装包已失效</h1>
        <p>请前往下载中心查看当前可用的版本。</p>
        <a href="/download">前往下载中心</a>
      </main>
    );
  const unsupported = os === "ios" || os === "harmony";
  return (
    <main className="apk-page">
      <section className="apk-hero">
        <div>
          <span>
            <Smartphone />
            Android 版
          </span>
          <h1>小熊日程</h1>
          <p>
            v{row.Version} · APK · {(row.Size / 1048576).toFixed(1)} MB
          </p>
        </div>
        <i className="bear" aria-hidden="true" />
      </section>
      {unsupported ? (
        <section className="apk-guide">
          <h2>此安装包仅适用于 Android</h2>
          <p>
            {os === "ios" ? "iOS" : "鸿蒙原生"}{" "}
            版稍后提供。可复制链接到安卓手机打开。
          </p>
          <CopyLink row={row} />
        </section>
      ) : wechat ? (
        <section className="apk-guide">
          <h2>请在浏览器中打开</h2>
          <ol>
            <li>
              点击微信右上角的 <b>···</b> 菜单
            </li>
            <li>选择「在浏览器打开」，再下载 APK</li>
          </ol>
          <p>找不到该选项？复制链接，粘贴到手机浏览器中打开。</p>
          <CopyLink row={row} />
        </section>
      ) : (
        <section className="apk-guide">
          <a
            className="apk-download"
            href={
              "/downloads/" + encodeURIComponent(row.ID) + "?platform=android"
            }
          >
            <Download />
            下载 Android 安装包
          </a>
          <p>下载完成后，打开 APK 文件，按系统提示完成安装。</p>
        </section>
      )}
      {row.Changes?.length > 0 && (
        <section className="apk-notes">
          <h2>版本更新</h2>
          <ul>
            {row.Changes.map((item, i) => (
              <li key={i}>{item}</li>
            ))}
          </ul>
        </section>
      )}
      <a href="/download">查看全部平台</a>
    </main>
  );
}

export function ApkNav({ guide }: { guide: boolean }) {
  return guide && wechat ? (
    <span className="apk-nav">
      点微信右上角 <b>···</b> <ArrowUpRight aria-hidden="true" />
    </span>
  ) : (
    <a className="apk-nav" href="/download">
      下载中心
    </a>
  );
}
