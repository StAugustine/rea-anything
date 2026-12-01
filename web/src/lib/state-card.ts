import { limitationName, waitText } from "./format";
import { isFirstLoad, isIndexing } from "./stage";
import { checkName } from "./origin-names";
import { currentStep, prepTitle, type PrepEvent } from "./prep";
import type { Tone } from "./progress";
import type { ActivityEvent, JobStatus, Limitation } from "./types";

export type CardKey =
  | "queued"
  | "starting"
  | "indexing"
  | "reading"
  | "wrapping"
  | "completed"
  | "limited"
  | "budget_run"
  | "step_limit"
  | "token_limit"
  | "timeout"
  | "stopped_partial"
  | "stopped_empty"
  | "out_of_memory"
  | "key_rejected"
  | "key_no_credit"
  | "model_down"
  | "budget_daily"
  | "budget_platform"
  | "pricing"
  | "key_gone"
  | "file_gone"
  | "transfer_slow"
  | "no_program"
  | "source_code"
  | "too_large"
  | "unsafe"
  | "unreadable"
  | "unsupported"
  | "failed_partial"
  | "failed_empty"
  | "taken_down";

export type CardAction = "report" | "retry" | "retry_key" | "upload" | "formats" | "takedown" | "copy";

export interface StateCard {
  key: CardKey;
  tone: Tone;
  label: string;
  title: string;
  body: string;
  actions: CardAction[];
}

export interface CardInput {
  status: JobStatus;
  error?: string | undefined;
  findings: number;
  origins?: number | undefined;
  limitations?: readonly Limitation[] | undefined;
  takenDown?: boolean | undefined;
  queuePosition?: number | undefined;
  waitSeconds?: number | undefined;
  activity?: ActivityEvent | undefined;
  prep?: PrepEvent | undefined;
  quietSeconds?: number | undefined;
  limited?: boolean | undefined;
  mine?: boolean | undefined;
  live?: boolean | undefined;
  spentUsd?: number | undefined;
  keySource?: string | undefined;
}

const midRunErrors = ["the analysis sandbox failed", "the analysis stopped because of an internal error", "the worker was stopped during the analysis", "worker restarted while the job was running"];

function refusal(error: string): { key: CardKey; title: string; body: string; actions: CardAction[] } | undefined {
  if (error.startsWith("today's platform budget is used up")) return { key: "budget_daily", title: "今日平台免费额度已用完，本次未启动。", body: "次日重置，也可改用个人密钥重试（不占平台额度）。", actions: ["retry_key", "upload"] };
  if (error === "the platform budget is exhausted") return { key: "budget_platform", title: "平台额度已耗尽，本次未启动。", body: "可改用个人密钥重试。", actions: ["retry_key", "upload"] };
  if (error.startsWith("model pricing could not be confirmed") || error.startsWith("spend tracking is unavailable")) return { key: "pricing", title: "未能确认模型价格，为避免超支已暂停启动。", body: "通常为临时故障，请稍后重试。", actions: ["retry"] };
  if (error === "the supplied model key is no longer available") return { key: "key_gone", title: "密钥已失效，本次未启动。", body: "密钥仅在内存暂存至任务启动。可重新填写密钥重试，或返回首页改用平台额度。", actions: ["retry_key", "upload"] };
  if (error === "the sample did not reach the analysis sandbox in time") return { key: "transfer_slow", title: "样本送往分析机太慢，分析未开始。", body: "与文件内容无关：这次服务器到分析机的线路太慢。未调用模型，未产生费用，可直接重试。", actions: ["retry"] };
  if (error === "the uploaded file is no longer available") return { key: "file_gone", title: "原始文件已过期销毁，无法分析。", body: "原始文件仅短期保留，如需分析请重新上传。", actions: ["upload"] };
  if (error === "the archive contains no program that can be analyzed") return { key: "no_program", title: "压缩包内未发现可分析的程序。", body: "未包含可识别的可执行文件、安装包或程序集。文件未提交给模型，未产生费用。", actions: ["upload", "formats"] };
  if (error.startsWith("the archive holds source code")) return { key: "source_code", title: "压缩包内为源代码，而非编译产物。", body: "本平台仅分析编译后的程序与安装包，源码可直接阅读，无需逆向。", actions: ["upload", "formats"] };
  if (error === "the archive unpacks to more than the allowed size") return { key: "too_large", title: "压缩包解压后超出大小上限。", body: "建议单独上传其中的主程序。", actions: ["upload", "formats"] };
  if (error === "the archive uses a format or compression that cannot be read yet") {
    return { key: "unreadable", title: "已识别格式，但暂不支持该压缩方式或加密映像。", body: "常见于加密 macOS 磁盘映像（DMG），建议改传 PKG 安装包，或将 .app 打包为 ZIP。", actions: ["upload", "formats"] };
  }
  if (error === "the archive could not be unpacked safely") return { key: "unsafe", title: "压缩包存在路径越界风险，无法安全解压。", body: "包内含指向外部的路径或符号链接，建议单独上传主程序。", actions: ["upload", "formats"] };
  if (error === "this file type cannot be analyzed yet" || /^the main program in the archive is an? .+ file, which cannot be analyzed yet$/.test(error)) return { key: "unsupported", title: "已识别格式，但暂不支持分析。", body: "详情请参阅格式说明。", actions: ["formats", "upload"] };
  return undefined;
}

function modelFailure(error: string, ownKey: boolean): { key: CardKey; label: string; title: string; body: string; actions: CardAction[] } | undefined {
  if (error === "the model key was rejected") {
    return ownKey
      ? { key: "key_rejected", label: "密钥被拒", title: "密钥被模型服务拒绝，分析已中止；", body: "请检查密钥是否填写有误、已停用或无该模型权限，更换后重试。", actions: ["retry_key", "upload"] }
      : { key: "key_rejected", label: "平台异常", title: "平台模型密钥异常，分析已中止；", body: "与上传文件无关，请稍后重试或改用个人密钥。", actions: ["retry", "retry_key"] };
  }
  if (error === "the model key has no credit left") {
    return ownKey
      ? { key: "key_no_credit", label: "余额不足", title: "密钥余额不足或额度耗尽，分析已中止；", body: "充值或更换密钥后重试。", actions: ["retry_key", "upload"] }
      : { key: "key_no_credit", label: "平台异常", title: "平台模型额度已耗尽，分析已中止；", body: "与上传文件无关，请稍后重试或改用个人密钥。", actions: ["retry", "retry_key"] };
  }
  if (error === "the model service could not be reached") {
    return { key: "model_down", label: "服务不可达", title: "暂时无法连接模型服务，分析已中止；", body: "通常为临时网络波动，请几分钟后重试。", actions: ["retry"] };
  }
  return undefined;
}

function running(input: CardInput): StateCard {
  if (input.live === false) {
    return { key: "reading", tone: "run", label: "分析中", title: "正在分析，打开可查看实时进度。", body: "新发现将实时显示在图谱上。", actions: ["copy"] };
  }
  const activity = input.activity;
  if (activity?.tool === "write_overview") {
    return { key: "wrapping", tone: "run", label: "整理中", title: "正在生成报告，并隐去密钥与隐私信息。", body: "脱敏在服务端入库前完成。", actions: [] };
  }
  if (input.findings === 0 && (activity === undefined || activity.calls === 0) && activity?.in_flight !== true) {
    const step = currentStep(input.prep);
    const label = step === "unpack" ? "拆包识别" : step === "transfer" || step === "verify" ? "送入沙箱" : "启动沙箱";
    return { key: "starting", tone: "run", label, title: `${prepTitle(input.prep)}。`, body: "默认断网（仅放行模型接口），分析结束即销毁。", actions: ["copy"] };
  }
  const quiet = input.quietSeconds ?? 0;
  if (isIndexing(activity, quiet)) {
    const title = isFirstLoad(activity) ? "正在首次加载代码，期间暂不会生成新节点。" : "一段时间内未产生新发现，沙箱仍在运行。";
    return { key: "indexing", tone: "run", label: "正在索引", title, body: "分析在云端进行，可关闭页面稍后查看。", actions: ["copy"] };
  }
  const what = activity && activity.tool !== "emit_finding" && activity.tool !== "other" ? `正在执行：${checkName(activity.tool)}${activity.symbol ? ` · ${activity.symbol}` : ""}。` : "正在分析该应用。";
  return { key: "reading", tone: "run", label: "分析中", title: what, body: "新发现将实时呈现在图谱上，点击即可查看证据。", actions: ["copy"] };
}

function ended(input: CardInput): StateCard {
  const error = input.error ?? "";
  const some = input.findings > 0;
  const count = `${input.findings} 条发现`;
  if (input.status === "completed") {
    const limitations = input.limitations ?? [];
    const places = input.origins === undefined ? "" : `，${input.origins} 处出处`;
    if (limitations.length > 0 || input.limited === true) {
      const reasons = [...new Set(limitations.map((item) => limitationName(item.kind)))].join("、");
      const title = reasons ? `分析完成，但该应用${reasons}，结果有限。` : "分析完成，但结果有限。";
      return { key: "limited", tone: "early", label: "完成 · 结果有限", title, body: `${count}${places}。未覆盖范围已列于报告中。`, actions: ["report"] };
    }
    const audience = input.mine === false ? "此为公开地图。" : "已公开，展示在公开地图里；如需删除请发邮件联系。";
    return { key: "completed", tone: "done", label: "完成", title: `分析完成：${count}${places}。`, body: audience, actions: ["report"] };
  }
  const keptCount = `已保留 ${input.findings} 条已有发现`;
  const gaps = some ? "图谱可能不完整，未分析部分未包含在内。" : "本次未产生有效结果。";
  const limitActions: CardAction[] = some ? ["report", "retry"] : ["retry"];
  const limitTone: Tone = some ? "early" : "none";
  const limitLabel = some ? "提前结束" : "无结果";
  if (input.status === "budget_exceeded" && error === "run budget exceeded") {
    return {
      key: "budget_run",
      tone: limitTone,
      label: limitLabel,
      title: some ? `已达单次费用上限，${keptCount}。` : "已达单次费用上限，暂未产生发现。",
      body: `平台额度与自带密钥适用相同的单次上限，大型应用可能无法一次读完。${gaps}`,
      actions: limitActions,
    };
  }
  if (input.status === "step_limit") {
    return { key: "step_limit", tone: limitTone, label: limitLabel, title: some ? `已达分析步数上限，${keptCount}。` : "已达分析步数上限，暂未产生发现。", body: gaps, actions: limitActions };
  }
  if (input.status === "token_limit") {
    return { key: "token_limit", tone: limitTone, label: limitLabel, title: some ? `已达模型用量上限，${keptCount}。` : "已达模型用量上限，暂未产生发现。", body: gaps, actions: limitActions };
  }
  if (input.status === "timeout") {
    return {
      key: "timeout",
      tone: limitTone,
      label: some ? "超时" : "无结果",
      title: some ? `分析超时已中止，${keptCount}。` : "分析超时已中止，暂未产生发现。",
      body: `${gaps}可尝试重新运行。`,
      actions: limitActions,
    };
  }
  const refused = refusal(error);
  if (refused) return { ...refused, tone: "none", label: "未启动" };
  const modelCard = modelFailure(error, input.keySource === "user");
  if (modelCard) {
    const title = some ? `${modelCard.title}${keptCount}。` : `${modelCard.title.replace(/；$/, "")}，未产生发现。`;
    const actions: CardAction[] = some ? ["report", ...modelCard.actions] : modelCard.actions;
    return { key: modelCard.key, tone: some ? "early" : "none", label: modelCard.label, title, body: modelCard.body, actions };
  }
  if (error === "the analysis ran out of memory") {
    const advice = "该文件超出沙箱内存上限，重试大概率仍会失败。建议仅上传主程序或较小版本。";
    return some
      ? { key: "out_of_memory", tone: "early", label: "内存不足", title: `分析时内存不足已中止，${keptCount}。`, body: advice, actions: ["report", "upload"] }
      : { key: "out_of_memory", tone: "none", label: "内存不足", title: "分析时内存不足已中止，未产生发现。", body: advice, actions: ["upload", "formats"] };
  }
  if (midRunErrors.includes(error)) {
    const ownKey = input.keySource === "platform" ? "" : "；若使用个人密钥，请先确认密钥可用且余额充足";
    const cause = `未记录具体原因：可能为服务端故障，或样本触发了分析工具异常${ownKey}。`;
    const spent = input.spentUsd === 0 ? "" : "中止前可能已产生少量费用。";
    return some
      ? { key: "stopped_partial", tone: "early", label: "中途中断", title: `分析中途中断，${keptCount}。`, body: `${cause}可先查看已有结果或重试。`, actions: ["report", "retry"] }
      : { key: "stopped_empty", tone: "none", label: "无结果", title: "分析中途中断，未产生发现。", body: `${cause}${spent}`, actions: ["retry"] };
  }
  return some
    ? { key: "failed_partial", tone: "early", label: "未完成", title: `分析未完成，${keptCount}。`, body: "可先查看已有结果或重试。", actions: ["report", "retry"] }
    : { key: "failed_empty", tone: "none", label: "未完成", title: "分析未完成，未产生发现。", body: "可尝试重试。", actions: ["retry"] };
}

export function stateCard(input: CardInput): StateCard {
  if (input.takenDown === true) {
    return { key: "taken_down", tone: "none", label: "已下架", title: "该报告因举报已被下架，无法再公开。", body: "仅本人仍可查看；同一文件也不再接受新的分析。申诉请发邮件至 hello@wqu.guru。", actions: ["takedown"] };
  }
  if (input.status === "queued") {
    const place = Math.max(1, input.queuePosition ?? 1);
    const wait = waitText(input.waitSeconds ?? 0).replace("预计约 ", "");
    if (input.live === false || input.queuePosition === undefined) {
      return { key: "queued", tone: "wait", label: "排队中", title: "排队中，轮到后将自动开始。", body: "打开可查看当前队列位置。", actions: ["copy"] };
    }
    const title = place <= 1 ? "即将开始。" : `当前排第 ${place} 位${wait ? `，预计约 ${wait}后开始` : ""}。`;
    return { key: "queued", tone: "wait", label: "排队中", title, body: "可随时关闭页面，轮到后将自动开始。", actions: ["copy"] };
  }
  if (input.status === "running") return running(input);
  return ended(input);
}
