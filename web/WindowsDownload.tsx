import React, { useRef } from "react";
import { ArrowRight, ArrowUpRight, CircleHelp, Download, Info, X } from "lucide-react";

// Fill in the public Product ID only after the Store listing is available.
// It is independent of the MSI catalog, update manifest and package identity.
const storeProductId: string = "";
const storeLink = /^[A-Z0-9]{12}$/.test(storeProductId)
  ? "https://apps.microsoft.com/detail/" + storeProductId
  : "";

function StoreIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M8 6a4 4 0 0 1 8 0" fill="none" stroke="#17203b" />
      <rect x="2" y="5.5" width="20" height="17" rx="3" fill="#17203b" />
      <path fill="#f25022" d="M7 9h4.6v4.6H7z" />
      <path fill="#7fba00" d="M12.4 9H17v4.6h-4.6z" />
      <path fill="#00a4ef" d="M7 14.4h4.6V19H7z" />
      <path fill="#ffb900" d="M12.4 14.4H17V19h-4.6z" />
    </svg>
  );
}

export function StoreButton({ compact = false }: { compact?: boolean }) {
  return storeLink ? (
    <a
      className="win-store"
      href={storeLink}
      aria-label="前往 Microsoft Store 获取 MSIX"
    >
      <StoreIcon />
      {compact ? "MSIX" : "Microsoft Store · MSIX"}
    </a>
  ) : (
    <button
      type="button"
      className="win-store"
      aria-label="MSIX 即将上架 Microsoft Store"
      disabled
    >
      <StoreIcon />
      MSIX · 即将上架
    </button>
  );
}

export function WindowsInstall({
  href,
  size,
  compatibility,
  children,
}: {
  href: string;
  size: string;
  compatibility: string;
  children: React.ReactNode;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  return (
    <>
      <div className="dl-links win-links">
        <a className="dl-primary" href={href}>
          <Download /> 下载 MSI 安装包
        </a>
        <StoreButton />
      </div>
      <div className="dl-links win-support">
        <button aria-haspopup="dialog" onClick={() => dialog.current?.showModal()}>
          <CircleHelp /> 安装方式怎么选？
        </button>
        {children}
      </div>
      <dialog
        className="win-guide"
        ref={dialog}
        aria-labelledby="win-guide-title"
        onClick={(e) => {
          if (e.target === e.currentTarget) dialog.current?.close();
        }}
      >
        <div>
          <h3 id="win-guide-title">
            Windows 安装方式怎么选？
            <button aria-label="关闭" onClick={() => dialog.current?.close()}>
              <X />
            </button>
          </h3>
          <section>
            <h4><Download /> 官网安装 · MSI</h4>
            <p>已安装官网版，或电脑无法使用微软商店时，建议选择 MSI。后续可在小熊日程内检查更新。</p>
            {compatibility && <p>{compatibility}</p>}
            <a href={href}>下载 MSI · {size} <ArrowRight /></a>
          </section>
          <section>
            <h4><StoreIcon /> Microsoft Store · MSIX</h4>
            <p>首次安装可从微软商店获取，后续更新由商店管理。</p>
            {storeLink ? (
              <a href={storeLink}>前往 Microsoft Store <ArrowUpRight /></a>
            ) : (
              <span>即将上架</span>
            )}
          </section>
          <div className="dl-tip">
            <Info /> 已有用户建议沿用原安装方式，避免电脑上出现两个启动入口。
          </div>
        </div>
      </dialog>
    </>
  );
}
