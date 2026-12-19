// =============== 分享短链识别 ===============
// 说明：搜索栏从整段分享文案提取首个规范短码，大小写保持不变。
// 边界：短码之后只接受文本分隔符，不把更长的路径、短码或查询串截断为合法链接。
const SHARE_LINK = /(?<![A-Za-z0-9_:/@%+.-])(?:[Hh][Tt][Tt][Pp][Ss]?:\/\/[^/\s?#]+\/community\/[A-Za-z0-9][A-Za-z0-9_-]{2,31}\/|[Dd][Ss][Bb][Oo][Xx]:\/\/community\/share\/)([A-Za-z0-9]{8})(?=$|[\s"'<>()[\]{}，。！？、；：）】》」』]|[.,;!](?=$|\s))/g;

/** 从规范官网短链、盒子协议或分享文案中提取有效的 8 位短码。 */
export function extractForumShareCode(text: string): string | undefined {
  for (const [link, code] of text.matchAll(SHARE_LINK)) {
    try {
      const url = new URL(link);
      if (url.hostname && !url.username && !url.password) {
        return code;
      }
    } catch {
      // 忽略无效网址，继续检查后续候选项。
    }
  }
  return undefined;
}
