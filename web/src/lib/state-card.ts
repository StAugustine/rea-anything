import { limitationName, waitText } from "./format";
import { isFirstLoad, isIndexing } from "./stage";
import { checkName } from "./origin-names";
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
  quietSeconds?: number | undefined;
  limited?: boolean | undefined;
  mine?: boolean | undefined;
  visibility?: "private" | "public" | undefined;
  live?: boolean | undefined;
  spentUsd?: number | undefined;
  keySource?: string | undefined;
}

const midRunErrors = ["the analysis sandbox failed", "the analysis stopped because of an internal error", "the worker was stopped during the analysis", "worker restarted while the job was running"];

function refusal(error: string): { key: CardKey; title: string; body: string; actions: CardAction[] } | undefined {
  if (error.startsWith("today's platform budget is used up")) return { key: "budget_daily", title: "今天的免费额度用完了，这次没有开始。", body: "明天会重置。也可以现在用自己的密钥再试一次，不占平台额度。", actions: ["retry_key", "upload"] };
  if (error === "the platform budget is exhausted") return { key: "budget_platform", title: "平台额度已经用尽，这次没有开始。", body: "可以用自己的密钥再试一次。", actions: ["retry_key", "upload"] };
  if (error.startsWith("model pricing could not be confirmed") || error.startsWith("spend tracking is unavailable")) return { key: "pricing", title: "没能确认模型的价格，为了不乱花钱没有开始。", body: "多半是暂时的，过一会儿再试。", actions: ["retry"] };
  if (error === "the supplied model key is no longer available") return { key: "key_gone", title: "你填的密钥已经不在了，这次没有开始。", body: "密钥只暂存到任务开始那一刻，不落盘。在这里再填一次密钥重试，或者回首页改用平台额度。", actions: ["retry_key", "upload"] };
  if (error === "the uploaded file is no longer available") return { key: "file_gone", title: "原始文件已经到期删除，没法分析。", body: "原始文件只保留很短的时间。需要的话重新上传一次。", actions: ["upload"] };
  if (error === "the archive contains no program that can be analyzed") return { key: "no_program", title: "这个压缩包里没有可以分析的程序。", body: "里面没有认得出的可执行文件、安装包或程序集。文件没有交给模型，没有产生花费。", actions: ["upload", "formats"] };
  if (error.startsWith("the archive holds source code")) return { key: "source_code", title: "这个包里是源代码，不是编译后的程序。", body: "这里分析的是编译好的程序。源代码直接读就可以，不需要逆向。", actions: ["upload", "formats"] };
  if (error === "the archive unpacks to more than the allowed size") return { key: "too_large", title: "这个压缩包解开之后超过了大小上限。", body: "可以只上传里面的主程序。", actions: ["upload", "formats"] };
  if (error === "the archive uses a format or compression that cannot be read yet") {
    return { key: "unreadable", title: "认出来了，但里面用的格式或压缩方式这里还读不了。", body: "常见的是加密的 macOS 磁盘映像，或者用了少见压缩方式的映像。可以上传厂商的 pkg，或者把里面的 .app 压成 zip。", actions: ["upload", "formats"] };
  }
  if (error === "the archive could not be unpacked safely") return { key: "unsafe", title: "这个压缩包没法安全地解开。", body: "里面有指向包外的路径或链接。可以只上传里面的主程序。", actions: ["upload", "formats"] };
  if (error === "this file type cannot be analyzed yet" || /^the main program in the archive is an? .+ file, which cannot be analyzed yet$/.test(error)) return { key: "unsupported", title: "认出来了，但这种程序还分析不了。", body: "支持哪些格式、各自能看到什么，见格式说明。", actions: ["formats", "upload"] };
  return undefined;
}

function modelFailure(error: string, ownKey: boolean): { key: CardKey; label: string; title: string; body: string; actions: CardAction[] } | undefined {
  if (error === "the model key was rejected") {
    return ownKey
      ? { key: "key_rejected", label: "密钥被拒", title: "你的密钥被模型服务拒绝了，分析停下了；", body: "可能是填错了、已经停用，或者没有这个模型的权限。换一个密钥再试一次。", actions: ["retry_key", "upload"] }
      : { key: "key_rejected", label: "平台出错", title: "平台的模型密钥出了问题，分析停下了；", body: "这不是你的文件的问题。过一会儿再试，或者改用自己的密钥。", actions: ["retry", "retry_key"] };
  }
  if (error === "the model key has no credit left") {
    return ownKey
      ? { key: "key_no_credit", label: "余额不足", title: "你的密钥余额不足或额度用完了，分析停下了；", body: "充值之后再试，或者换一个密钥。", actions: ["retry_key", "upload"] }
      : { key: "key_no_credit", label: "平台出错", title: "平台的模型额度用完了，分析停下了；", body: "这不是你的文件的问题。过一会儿再试，或者改用自己的密钥。", actions: ["retry", "retry_key"] };
  }
  if (error === "the model service could not be reached") {
    return { key: "model_down", label: "模型连不上", title: "模型服务暂时连不上，分析停下了；", body: "多半是暂时的，过几分钟再试一次。", actions: ["retry"] };
  }
  return undefined;
}

function running(input: CardInput): StateCard {
  if (input.live === false) {
    return { key: "reading", tone: "run", label: "分析中", title: "正在分析，打开可以看进度。", body: "新发现会实时出现在地图上。", actions: ["copy"] };
  }
  const activity = input.activity;
  if (activity?.tool === "write_overview") {
    return { key: "wrapping", tone: "run", label: "整理中", title: "正在整理报告，并隐去密钥和个人信息。", body: "脱敏在入库前完成，不靠前端遮挡。", actions: [] };
  }
  if (input.findings === 0 && (activity === undefined || activity.calls === 0) && activity?.in_flight !== true) {
    return { key: "starting", tone: "run", label: "启动沙箱", title: "正在准备一个只属于这次分析的沙箱。", body: "断网，只放行模型接口；跑完即销毁。", actions: ["copy"] };
  }
  const quiet = input.quietSeconds ?? 0;
  if (isIndexing(activity, quiet)) {
    const title = isFirstLoad(activity) ? "正在第一次载入代码，地图暂时不长新节点。" : "有一阵没有新发现了，沙箱还在跑。";
    return { key: "indexing", tone: "run", label: "在建索引", title, body: "分析在服务器上跑，可以先关掉页面，回来再看。", actions: ["copy"] };
  }
  const what = activity && activity.tool !== "emit_finding" && activity.tool !== "other" ? `正在读：${checkName(activity.tool)}${activity.symbol ? ` · ${activity.symbol}` : ""}。` : "正在读这个应用。";
  return { key: "reading", tone: "run", label: "分析中", title: what, body: "新发现会实时出现在地图上，点开就能看证据。", actions: ["copy"] };
}

function ended(input: CardInput): StateCard {
  const error = input.error ?? "";
  const some = input.findings > 0;
  const count = `${input.findings} 个发现`;
  if (input.status === "completed") {
    const limitations = input.limitations ?? [];
    const places = input.origins === undefined ? "" : `，${input.origins} 处出处`;
    if (limitations.length > 0 || input.limited === true) {
      const reasons = [...new Set(limitations.map((item) => limitationName(item.kind)))].join("、");
      const title = reasons ? `地图画完了，但这个应用${reasons}，结果有限。` : "地图画完了，但结果有限。";
      return { key: "limited", tone: "early", label: "完成 · 结果有限", title, body: `${count}${places}。哪里没读到，报告里写明了。`, actions: ["report"] };
    }
    const audience =
      input.mine === false
        ? "这是一张公开的地图，由上传者选择公开。"
        : input.visibility === "public"
          ? "这张地图已经公开，拿到链接的人都能看。可以在报告里改回仅自己可见。"
          : "默认只有你能看到。公开前可以在报告里再检查一遍。";
    return { key: "completed", tone: "done", label: "完成", title: `地图画完了：${count}${places}。`, body: audience, actions: ["report"] };
  }
  const keptCount = `已经找到的 ${input.findings} 个发现都保留了`;
  const gaps = some ? "地图可能缺了几块：没读完的部分不在里面。" : "这次没有可看的结果。";
  const limitActions: CardAction[] = some ? ["report", "retry"] : ["retry"];
  const limitTone: Tone = some ? "early" : "none";
  const limitLabel = some ? "提前收尾" : "没有结果";
  if (input.status === "budget_exceeded" && error === "run budget exceeded") {
    return {
      key: "budget_run",
      tone: limitTone,
      label: limitLabel,
      title: some ? `到了单次的花费上限，${keptCount}。` : "到了单次的花费上限，还没有产生发现。",
      body: `单次上限对平台额度和自带密钥是一样的，大应用可能一次读不完。${gaps}`,
      actions: limitActions,
    };
  }
  if (input.status === "step_limit") {
    return { key: "step_limit", tone: limitTone, label: limitLabel, title: some ? `分析步数到了上限，${keptCount}。` : "分析步数到了上限，还没有产生发现。", body: gaps, actions: limitActions };
  }
  if (input.status === "token_limit") {
    return { key: "token_limit", tone: limitTone, label: limitLabel, title: some ? `模型用量到了上限，${keptCount}。` : "模型用量到了上限，还没有产生发现。", body: gaps, actions: limitActions };
  }
  if (input.status === "timeout") {
    return {
      key: "timeout",
      tone: limitTone,
      label: some ? "超时" : "没有结果",
      title: some ? `分析超过了时间上限，已经停下；${keptCount}。` : "分析超过了时间上限，已经停下，还没有产生发现。",
      body: `${gaps}再试一次有时能跑完。`,
      actions: limitActions,
    };
  }
  const refused = refusal(error);
  if (refused) return { ...refused, tone: "none", label: "没有开始" };
  const modelCard = modelFailure(error, input.keySource === "user");
  if (modelCard) {
    const title = some ? `${modelCard.title}${keptCount}。` : `${modelCard.title}没有产生发现。`;
    const actions: CardAction[] = some ? ["report", ...modelCard.actions] : modelCard.actions;
    return { key: modelCard.key, tone: some ? "early" : "none", label: modelCard.label, title, body: modelCard.body, actions };
  }
  if (error === "the analysis ran out of memory") {
    const advice = "这个文件对分析沙箱的内存来说太大，再试多半也一样。可以只上传里面的主程序，或者换一个小一点的版本。";
    return some
      ? { key: "out_of_memory", tone: "early", label: "内存不够", title: `分析时内存不够，停下了；${keptCount}。`, body: advice, actions: ["report", "upload"] }
      : { key: "out_of_memory", tone: "none", label: "内存不够", title: "分析时内存不够，停下了，没有产生发现。", body: advice, actions: ["upload", "formats"] };
  }
  if (midRunErrors.includes(error)) {
    const ownKey = input.keySource === "platform" ? "" : "；用的是自己的密钥的话，先确认它可用、有余额";
    const cause = `这里没有记下具体原因：可能是分析这一侧的故障，也可能是这个文件让工具出了错${ownKey}。`;
    const spent = input.spentUsd === 0 ? "" : "停下之前可能已经产生少量花费。";
    return some
      ? { key: "stopped_partial", tone: "early", label: "中途停了", title: `分析中途停了，${keptCount}。`, body: `${cause}可以先看已有的结果，也可以再试一次。`, actions: ["report", "retry"] }
      : { key: "stopped_empty", tone: "none", label: "没有结果", title: "分析中途停了，没有产生发现。", body: `${cause}${spent}`, actions: ["retry"] };
  }
  return some
    ? { key: "failed_partial", tone: "early", label: "没有完成", title: `分析没有完成，${keptCount}。`, body: "可以先看已有的结果，也可以再试一次。", actions: ["report", "retry"] }
    : { key: "failed_empty", tone: "none", label: "没有完成", title: "分析没有完成，没有产生发现。", body: "可以再试一次。", actions: ["retry"] };
}

export function stateCard(input: CardInput): StateCard {
  if (input.takenDown === true) {
    return { key: "taken_down", tone: "none", label: "已下架", title: "这份报告因举报已被下架，不能再公开。", body: "只有你还能看到它。下架与申诉的流程见使用条款。", actions: ["takedown"] };
  }
  if (input.status === "queued") {
    const place = Math.max(1, input.queuePosition ?? 1);
    const wait = waitText(input.waitSeconds ?? 0).replace("大约还要等 ", "");
    if (input.live === false || input.queuePosition === undefined) {
      return { key: "queued", tone: "wait", label: "排队中", title: "在排队，轮到会自动开始。", body: "打开可以看排在第几位。", actions: ["copy"] };
    }
    const title = place <= 1 ? "下一个就是你。" : `你排在第 ${place} 位${wait ? `，预计约 ${wait}后开始` : ""}。`;
    return { key: "queued", tone: "wait", label: "排队中", title, body: "可以先关掉页面，轮到你会自动开始。", actions: ["copy"] };
  }
  if (input.status === "running") return running(input);
  return ended(input);
}
