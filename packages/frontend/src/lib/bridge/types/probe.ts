// 探测参数（数值三元组/超时/阈值）。
export interface ProbeNumericTriple {
  stage1: number;
  stage2: number;
  stage3: number;
}

export interface ProbeStageLimits {
  stage1?: number;
  stage2: number;
  stage3: number;
}

export interface ProbeTimeouts {
  stage1_ms: number;
  stage2_ms: number;
}

export interface ProbeThresholds {
  fallback_min_download_mb_s: number;
  max_tcp_latency_ms: number | null;
  max_tcp_jitter_ms: number;
  min_download_mb_s: number;
}
