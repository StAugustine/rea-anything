import type { Metadata } from "next";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import styles from "@/components/pages.module.css";
import { formatBytes, kindName, supportLabel, supportNote, type Support } from "@/lib/format";
import type { FormatSupport } from "@/lib/formats";
import { loadFormats } from "@/lib/server-api";

export const metadata: Metadata = { title: "支持的格式" };
export const dynamic = "force-dynamic";

const order: readonly Support[] = ["full", "metadata", "unsupported"];

const headings: Record<Support, string> = {
  full: "完整分析",
  metadata: "仅分析元数据",
  unsupported: "可识别，暂不支持分析",
};

function Group({ support, formats }: { support: Support; formats: FormatSupport[] }) {
  if (formats.length === 0) return null;
  return (
    <section>
      <h2>{headings[support]}</h2>
      <table className={styles.formats}>
        <thead>
          <tr>
            <th scope="col">格式</th>
            <th scope="col">支持程度</th>
            <th scope="col">{support === "unsupported" ? "替代方案" : "分析范围"}</th>
          </tr>
        </thead>
        <tbody>
          {formats.map((format) => (
            <tr key={format.kind}>
              <th scope="row">{kindName(format.kind)}</th>
              <td>{supportLabel(format.support)}</td>
              <td>{supportNote(format.kind, format.support)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

export default async function FormatsPage() {
  const { formats, maxUploadBytes } = await loadFormats();
  return (
    <div>
      <Header>
        <SiteNav />
      </Header>
      <main className={styles.prose}>
        <h1>支持的格式</h1>
        <p>
          文件类型按内容识别，不依赖扩展名。所有分析均为静态进行，不运行、不调试上传文件。
          {maxUploadBytes > 0 ? `单文件上限 ${formatBytes(maxUploadBytes)}。` : ""}
        </p>
        {formats.length === 0 ? <p>暂无法获取格式列表，请稍后重试。</p> : null}
        {order.map((support) => (
          <Group key={support} support={support} formats={formats.filter((format) => format.support === support)} />
        ))}
        <h2>未列出的格式</h2>
        <p>无法识别的文件将在上传时拦截。使用其他打包器的安装程序可能会被识别为普通可执行文件，此时仅能分析安装器本身。</p>
      </main>
      <SiteFooter />
    </div>
  );
}
