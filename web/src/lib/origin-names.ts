import type { Origin, OriginKind } from "./types";

const checkNames: Record<string, string> = {
  analyze_function: "函数分析",
  analyze_javascript_application: "JS 应用分析",
  binary_overview: "段与节概览",
  get_objc_classes: "ObjC 类清单",
  inspect_analysis_view: "JS 分析视图",
  inspect_android_class: "类检查",
  inspect_android_jni_bindings: "JNI 绑定",
  inspect_android_method: "方法检查",
  inspect_android_package: "安装包清单",
  inspect_binary_hardening: "加固检查",
  inspect_byte_entropy: "熵值",
  inspect_elf_dependencies: "ELF 依赖",
  inspect_elf_notes: "ELF 注记",
  inspect_go_binary: "Go 特征",
  inspect_managed_artifact: "托管元数据",
  inspect_managed_members: "托管成员",
  inspect_managed_native_boundaries: "托管与原生边界",
  inspect_native_exports: "导出表",
  inspect_native_initializers: "初始化函数",
  inspect_pe_certificates: "PE 签名",
  inspect_pe_imports: "PE 导入表",
  inspect_pe_load_config: "PE 加载配置",
  inspect_pe_resources: "PE 资源",
  inspect_rust_binary: "Rust 特征",
  open_binary: "打开程序",
  procedure_callees: "调用了谁",
  procedure_callers: "被谁调用",
  procedure_pseudo_code: "反编译",
  search_android_classes: "类检索",
  search_procedures: "函数检索",
  search_strings: "字符串检索",
  trace_android_references: "引用追踪",
  trace_application_feature: "功能追踪",
  trace_dylib_resolution: "动态库解析",
  trace_feature: "特征追踪",
  trace_javascript_semantics: "JS 语义追踪",
  user_strings: "字符串表",
  member_refs: "成员引用表",
  call_edges: "调用边",
  emit_finding: "记录发现",
  write_overview: "整理概览",
  other: "其他检查",
};

export const kindNames: Record<OriginKind, string> = {
  class: "类",
  file: "文件",
  function: "函数",
  check: "检查项",
  other: "其他",
};

export function checkName(key: string): string {
  return checkNames[key] ?? key;
}

export function hasCheckName(key: string): boolean {
  return Object.hasOwn(checkNames, key);
}

export function originId(origin: Origin): string {
  return origin.kind === "other" ? "other:其他" : `${origin.kind}:${origin.key}`;
}

export function originLabel(origin: Origin): string {
  switch (origin.kind) {
    case "class":
      return origin.key.split(/[.$]|::/).filter((part) => part !== "").at(-1) ?? origin.key;
    case "file":
      return origin.key.split("/").filter((part) => part !== "").at(-1) ?? origin.key;
    case "check":
      return checkName(origin.key);
    case "function":
      return origin.key;
    case "other":
      return "其他";
  }
}

export function originTitle(origin: Origin): string {
  if (origin.kind === "other") return "认不出具体出处的证据";
  return `${kindNames[origin.kind]} · ${origin.key}`;
}
