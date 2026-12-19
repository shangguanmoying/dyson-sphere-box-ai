package community

// 文件职责：定义共享头衔摘要。
// 使用：论坛和共创成员墙。
// 边界：仅映射服务端当前生效的头衔。

// TitleBadge 描述作者当前佩戴的头衔。
// 职责：承载署名胶囊所需的摘要字段。
// 使用：帖子、回复、作者主页与成长中心展示。
// 边界：由服务端返回当前生效的头衔。
type TitleBadge struct {
	// Code 职责：标识头衔；使用：比较头衔并提交佩戴请求；边界：使用服务端提供的稳定编码。
	Code string `json:"code"`
	// Name 职责：保存头衔名称；使用：胶囊文案；边界：纯文本。
	Name string `json:"name"`
	// Category 职责：标识头衔类别；使用：分类展示；边界：契约值为 level、achievement、sponsor 或 official。
	Category string `json:"category"`
	// Style 职责：指定头衔视觉样式；使用：胶囊样式映射；边界：契约值为 basic、advanced、rare、sponsor 或 official。
	Style string `json:"style"`
	// Icon 职责：透传内置图标标识；使用：头衔胶囊选择图标；边界：空值省略，非空契约值为 none、star、shield、crown、spark 或 orbit。
	Icon string `json:"icon,omitempty"`
	// Description 职责：透传头衔说明；使用：展示当前佩戴头衔的详情；边界：内容为纯文本，空值省略。
	Description string `json:"description,omitempty"`
	// GrantedAt 职责：透传头衔授予时间；使用：展示当前佩戴头衔的获得时间；边界：保留服务端时间字符串，空值省略。
	GrantedAt string `json:"grantedAt,omitempty"`
	// CoverImage 职责：透传头衔封面图片地址；使用：展示佩戴头衔的封面；边界：地址由服务端提供，空值省略。
	CoverImage string `json:"coverImage,omitempty"`
	// OrnamentImage 职责：透传头衔装饰图片地址；使用：展示佩戴头衔的装饰；边界：地址由服务端提供，空值省略。
	OrnamentImage string `json:"ornamentImage,omitempty"`
	// OrnamentPosition 职责：透传装饰图片位置；使用：布置头衔装饰；边界：空值省略，非空契约值为 top-left、top-right、left 或 right。
	OrnamentPosition string `json:"ornamentPosition,omitempty"`
}
