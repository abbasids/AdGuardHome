/**
 * DNS rewrite settings
 */
export interface RewriteSettings {
    /** indicates whether rewrites are applied */
    enabled?: boolean;
    /** indicates whether A/AAAA rewrites automatically synthesize PTR records */
    auto_ptr?: boolean;
}
