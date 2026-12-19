export namespace ai {
	
	export class PlanSupply {
	    itemName: string;
	    ratePerMinute: number;
	    mode?: string;
	
	    static createFrom(source: any = {}) {
	        return new PlanSupply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemName = source["itemName"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.mode = source["mode"];
	    }
	}
	export class PlanTarget {
	    itemName: string;
	    ratePerMinute: number;
	
	    static createFrom(source: any = {}) {
	        return new PlanTarget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemName = source["itemName"];
	        this.ratePerMinute = source["ratePerMinute"];
	    }
	}
	export class PlanRequest {
	    description: string;
	    targets?: PlanTarget[];
	    externalSupplies?: PlanSupply[];
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new PlanRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.description = source["description"];
	        this.targets = this.convertValues(source["targets"], PlanTarget);
	        this.externalSupplies = this.convertValues(source["externalSupplies"], PlanSupply);
	        this.note = source["note"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PlanStep {
	    key: string;
	    title: string;
	    detail?: string;
	    elapsedMs?: number;
	
	    static createFrom(source: any = {}) {
	        return new PlanStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.title = source["title"];
	        this.detail = source["detail"];
	        this.elapsedMs = source["elapsedMs"];
	    }
	}
	export class TokenUsage {
	    promptTokens: number;
	    completionTokens: number;
	    totalTokens: number;
	
	    static createFrom(source: any = {}) {
	        return new TokenUsage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.promptTokens = source["promptTokens"];
	        this.completionTokens = source["completionTokens"];
	        this.totalTokens = source["totalTokens"];
	    }
	}
	export class PlanSettings {
	    proliferator?: string;
	    proliferatorPoints?: number;
	    beltLv?: number;
	    inserterLv?: number;
	    stackLabs?: number;
	    density?: string;
	
	    static createFrom(source: any = {}) {
	        return new PlanSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.proliferator = source["proliferator"];
	        this.proliferatorPoints = source["proliferatorPoints"];
	        this.beltLv = source["beltLv"];
	        this.inserterLv = source["inserterLv"];
	        this.stackLabs = source["stackLabs"];
	        this.density = source["density"];
	    }
	}
	export class SuggestionSupply {
	    itemId: number;
	    name: string;
	    ratePerMinute: number;
	    rateExact?: string;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new SuggestionSupply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.rateExact = source["rateExact"];
	        this.mode = source["mode"];
	    }
	}
	export class SuggestionTarget {
	    itemId: number;
	    name: string;
	    ratePerMinute: number;
	    rateExact?: string;
	
	    static createFrom(source: any = {}) {
	        return new SuggestionTarget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.rateExact = source["rateExact"];
	    }
	}
	export class PlanSuggestion {
	    targets: SuggestionTarget[];
	    supplies: SuggestionSupply[];
	    settings?: PlanSettings;
	    deliverItemIds?: number[];
	    externalNames?: string[];
	
	    static createFrom(source: any = {}) {
	        return new PlanSuggestion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = this.convertValues(source["targets"], SuggestionTarget);
	        this.supplies = this.convertValues(source["supplies"], SuggestionSupply);
	        this.settings = this.convertValues(source["settings"], PlanSettings);
	        this.deliverItemIds = source["deliverItemIds"];
	        this.externalNames = source["externalNames"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PlanResult {
	    request: any;
	    suggestion: PlanSuggestion;
	    rationale?: string;
	    matchedTargets?: string[];
	    warnings?: string[];
	    engine?: string;
	    model?: string;
	    elapsedMs: number;
	    modelElapsedMs?: number;
	    mapElapsedMs?: number;
	    usage?: TokenUsage;
	    steps?: PlanStep[];
	
	    static createFrom(source: any = {}) {
	        return new PlanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.request = source["request"];
	        this.suggestion = this.convertValues(source["suggestion"], PlanSuggestion);
	        this.rationale = source["rationale"];
	        this.matchedTargets = source["matchedTargets"];
	        this.warnings = source["warnings"];
	        this.engine = source["engine"];
	        this.model = source["model"];
	        this.elapsedMs = source["elapsedMs"];
	        this.modelElapsedMs = source["modelElapsedMs"];
	        this.mapElapsedMs = source["mapElapsedMs"];
	        this.usage = this.convertValues(source["usage"], TokenUsage);
	        this.steps = this.convertValues(source["steps"], PlanStep);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	
	
	

}

export namespace announcement {
	
	export class NoticeDetailDTO {
	    subjectId: string;
	    serverTime: string;
	    item: system.ClientNoticeHistoryEntry;
	
	    static createFrom(source: any = {}) {
	        return new NoticeDetailDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.subjectId = source["subjectId"];
	        this.serverTime = source["serverTime"];
	        this.item = this.convertValues(source["item"], system.ClientNoticeHistoryEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NoticeHistoryDTO {
	    subjectId: string;
	    serverTime: string;
	    list: system.ClientNoticeHistoryEntry[];
	    total: number;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new NoticeHistoryDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.subjectId = source["subjectId"];
	        this.serverTime = source["serverTime"];
	        this.list = this.convertValues(source["list"], system.ClientNoticeHistoryEntry);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NoticeLatestDTO {
	    subjectId: string;
	    serverTime: string;
	    item?: system.ClientNoticeItem;
	
	    static createFrom(source: any = {}) {
	        return new NoticeLatestDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.subjectId = source["subjectId"];
	        this.serverTime = source["serverTime"];
	        this.item = this.convertValues(source["item"], system.ClientNoticeItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace blueprint {
	
	export class Area {
	    index: number;
	    parentIndex: number;
	    tropicAnchor: number;
	    areaSegments: number;
	    anchorLocalOffsetX: number;
	    anchorLocalOffsetY: number;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new Area(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.parentIndex = source["parentIndex"];
	        this.tropicAnchor = source["tropicAnchor"];
	        this.areaSegments = source["areaSegments"];
	        this.anchorLocalOffsetX = source["anchorLocalOffsetX"];
	        this.anchorLocalOffsetY = source["anchorLocalOffsetY"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class Point {
	    x: number;
	    y: number;
	    z: number;
	
	    static createFrom(source: any = {}) {
	        return new Point(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	    }
	}
	export class Building {
	    num: number;
	    recordLayout: string;
	    index: number;
	    itemId: number;
	    modelIndex: number;
	    areaIndex: number;
	    localOffset: Point;
	    yaw: number;
	    tilt: number;
	    pitch: number;
	    localOffset2: Point;
	    yaw2: number;
	    tilt2: number;
	    pitch2: number;
	    outputObjIdx: number;
	    inputObjIdx: number;
	    outputToSlot: number;
	    inputFromSlot: number;
	    outputFromSlot: number;
	    inputToSlot: number;
	    outputOffset: number;
	    inputOffset: number;
	    recipeId: number;
	    filterId: number;
	    parameters: number[];
	    content: string;
	    rawTail?: number[];
	
	    static createFrom(source: any = {}) {
	        return new Building(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.num = source["num"];
	        this.recordLayout = source["recordLayout"];
	        this.index = source["index"];
	        this.itemId = source["itemId"];
	        this.modelIndex = source["modelIndex"];
	        this.areaIndex = source["areaIndex"];
	        this.localOffset = this.convertValues(source["localOffset"], Point);
	        this.yaw = source["yaw"];
	        this.tilt = source["tilt"];
	        this.pitch = source["pitch"];
	        this.localOffset2 = this.convertValues(source["localOffset2"], Point);
	        this.yaw2 = source["yaw2"];
	        this.tilt2 = source["tilt2"];
	        this.pitch2 = source["pitch2"];
	        this.outputObjIdx = source["outputObjIdx"];
	        this.inputObjIdx = source["inputObjIdx"];
	        this.outputToSlot = source["outputToSlot"];
	        this.inputFromSlot = source["inputFromSlot"];
	        this.outputFromSlot = source["outputFromSlot"];
	        this.inputToSlot = source["inputToSlot"];
	        this.outputOffset = source["outputOffset"];
	        this.inputOffset = source["inputOffset"];
	        this.recipeId = source["recipeId"];
	        this.filterId = source["filterId"];
	        this.parameters = source["parameters"];
	        this.content = source["content"];
	        this.rawTail = source["rawTail"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Summary {
	    buildingCount: number;
	    areaCount: number;
	    itemCounts: Record<number, number>;
	
	    static createFrom(source: any = {}) {
	        return new Summary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.buildingCount = source["buildingCount"];
	        this.areaCount = source["areaCount"];
	        this.itemCounts = source["itemCounts"];
	    }
	}
	export class ReformRect {
	    reserved: number;
	    x: number;
	    y: number;
	    w: number;
	    h: number;
	    data: number;
	    areaIndex: number;
	
	    static createFrom(source: any = {}) {
	        return new ReformRect(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reserved = source["reserved"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	        this.data = source["data"];
	        this.areaIndex = source["areaIndex"];
	    }
	}
	export class ReformData {
	    reserved: number;
	    rects: ReformRect[];
	    customReformColorMask: number;
	    customReformColors: number[];
	
	    static createFrom(source: any = {}) {
	        return new ReformData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reserved = source["reserved"];
	        this.rects = this.convertValues(source["rects"], ReformRect);
	        this.customReformColorMask = source["customReformColorMask"];
	        this.customReformColors = source["customReformColors"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PointInt {
	    x: number;
	    y: number;
	
	    static createFrom(source: any = {}) {
	        return new PointInt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	    }
	}
	export class Document {
	    envelopeVersion: number;
	    binaryVersion: number;
	    name: string;
	    description: string;
	    author: string;
	    gameVersion: string;
	    createdAt: string;
	    checksum: string;
	    checksumValid: boolean;
	    cursorOffset: PointInt;
	    cursorTargetArea: number;
	    dragBoxSize: PointInt;
	    primaryAreaIndex: number;
	    areas: Area[];
	    buildings: Building[];
	    patch: number;
	    reform?: ReformData;
	    trailingBytes: number;
	    rawTail?: number[];
	    envelopeFields?: string[];
	    originalGzip?: number[];
	    summary: Summary;
	
	    static createFrom(source: any = {}) {
	        return new Document(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.envelopeVersion = source["envelopeVersion"];
	        this.binaryVersion = source["binaryVersion"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.author = source["author"];
	        this.gameVersion = source["gameVersion"];
	        this.createdAt = source["createdAt"];
	        this.checksum = source["checksum"];
	        this.checksumValid = source["checksumValid"];
	        this.cursorOffset = this.convertValues(source["cursorOffset"], PointInt);
	        this.cursorTargetArea = source["cursorTargetArea"];
	        this.dragBoxSize = this.convertValues(source["dragBoxSize"], PointInt);
	        this.primaryAreaIndex = source["primaryAreaIndex"];
	        this.areas = this.convertValues(source["areas"], Area);
	        this.buildings = this.convertValues(source["buildings"], Building);
	        this.patch = source["patch"];
	        this.reform = this.convertValues(source["reform"], ReformData);
	        this.trailingBytes = source["trailingBytes"];
	        this.rawTail = source["rawTail"];
	        this.envelopeFields = source["envelopeFields"];
	        this.originalGzip = source["originalGzip"];
	        this.summary = this.convertValues(source["summary"], Summary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EncodeResult {
	    blueprintRef?: string;
	    blueprintLength?: number;
	    blueprint: string;
	    length: number;
	    checksum: string;
	    verified: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EncodeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.blueprintRef = source["blueprintRef"];
	        this.blueprintLength = source["blueprintLength"];
	        this.blueprint = source["blueprint"];
	        this.length = source["length"];
	        this.checksum = source["checksum"];
	        this.verified = source["verified"];
	    }
	}
	
	
	
	

}

export namespace build {
	
	export class StationPortAddress {
	    stationIndex: number;
	    slot: number;
	
	    static createFrom(source: any = {}) {
	        return new StationPortAddress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stationIndex = source["stationIndex"];
	        this.slot = source["slot"];
	    }
	}
	export class BoundaryPort {
	    stationPort?: StationPortAddress;
	    edgeId: string;
	    itemId: number;
	    kind: string;
	    ratePerMinute: number;
	    ratePerMinuteExact?: quant.ExactNumber;
	    buildingIndex: number;
	    areaIndex: number;
	    x: number;
	    y: number;
	    z: number;
	
	    static createFrom(source: any = {}) {
	        return new BoundaryPort(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stationPort = this.convertValues(source["stationPort"], StationPortAddress);
	        this.edgeId = source["edgeId"];
	        this.itemId = source["itemId"];
	        this.kind = source["kind"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.ratePerMinuteExact = this.convertValues(source["ratePerMinuteExact"], quant.ExactNumber);
	        this.buildingIndex = source["buildingIndex"];
	        this.areaIndex = source["areaIndex"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PreviewBuildingRecord {
	    num: number;
	    recordLayout: string;
	    index: number;
	    itemId: number;
	    modelIndex: number;
	    areaIndex: number;
	    localOffset: blueprint.Point;
	    yaw: number;
	    tilt: number;
	    pitch: number;
	    localOffset2: blueprint.Point;
	    yaw2: number;
	    tilt2: number;
	    pitch2: number;
	    outputObjIdx: number;
	    inputObjIdx: number;
	    outputToSlot: number;
	    inputFromSlot: number;
	    outputFromSlot: number;
	    inputToSlot: number;
	    outputOffset: number;
	    inputOffset: number;
	    recipeId: number;
	    filterId: number;
	    parameters: number[];
	    content: string;
	    rawTail?: number[];
	    isTemporary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PreviewBuildingRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.num = source["num"];
	        this.recordLayout = source["recordLayout"];
	        this.index = source["index"];
	        this.itemId = source["itemId"];
	        this.modelIndex = source["modelIndex"];
	        this.areaIndex = source["areaIndex"];
	        this.localOffset = this.convertValues(source["localOffset"], blueprint.Point);
	        this.yaw = source["yaw"];
	        this.tilt = source["tilt"];
	        this.pitch = source["pitch"];
	        this.localOffset2 = this.convertValues(source["localOffset2"], blueprint.Point);
	        this.yaw2 = source["yaw2"];
	        this.tilt2 = source["tilt2"];
	        this.pitch2 = source["pitch2"];
	        this.outputObjIdx = source["outputObjIdx"];
	        this.inputObjIdx = source["inputObjIdx"];
	        this.outputToSlot = source["outputToSlot"];
	        this.inputFromSlot = source["inputFromSlot"];
	        this.outputFromSlot = source["outputFromSlot"];
	        this.inputToSlot = source["inputToSlot"];
	        this.outputOffset = source["outputOffset"];
	        this.inputOffset = source["inputOffset"];
	        this.recipeId = source["recipeId"];
	        this.filterId = source["filterId"];
	        this.parameters = source["parameters"];
	        this.content = source["content"];
	        this.rawTail = source["rawTail"];
	        this.isTemporary = source["isTemporary"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PreviewModule {
	    id: string;
	    name: string;
	    productionIndex: number;
	    mainItemId?: number;
	    recipeId?: number;
	    machineId?: number;
	    machineCount?: number;
	
	    static createFrom(source: any = {}) {
	        return new PreviewModule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.productionIndex = source["productionIndex"];
	        this.mainItemId = source["mainItemId"];
	        this.recipeId = source["recipeId"];
	        this.machineId = source["machineId"];
	        this.machineCount = source["machineCount"];
	    }
	}
	export class BuildingBatch {
	    module: PreviewModule;
	    batchIndex: number;
	    batchCount: number;
	    buildings: PreviewBuildingRecord[];
	    areas: preview.Area[];
	
	    static createFrom(source: any = {}) {
	        return new BuildingBatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.module = this.convertValues(source["module"], PreviewModule);
	        this.batchIndex = source["batchIndex"];
	        this.batchCount = source["batchCount"];
	        this.buildings = this.convertValues(source["buildings"], PreviewBuildingRecord);
	        this.areas = this.convertValues(source["areas"], preview.Area);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CandidatePreviewPlan {
	    id: string;
	    ordinal: number;
	
	    static createFrom(source: any = {}) {
	        return new CandidatePreviewPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.ordinal = source["ordinal"];
	    }
	}
	export class DensityLatitudeOption {
	    value: string;
	    label: string;
	    description: string;
	    tier: number;
	    position: string;
	    latitudeLow: number;
	    latitudeHigh: number;
	
	    static createFrom(source: any = {}) {
	        return new DensityLatitudeOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.value = source["value"];
	        this.label = source["label"];
	        this.description = source["description"];
	        this.tier = source["tier"];
	        this.position = source["position"];
	        this.latitudeLow = source["latitudeLow"];
	        this.latitudeHigh = source["latitudeHigh"];
	    }
	}
	export class DensityProductionReport {
	    referenceMachines: number;
	    productionIndex: number;
	    machineId: number;
	    machineCount: number;
	    pairedMachines: number;
	    rowMachines: number;
	    singleMachines: number;
	
	    static createFrom(source: any = {}) {
	        return new DensityProductionReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.referenceMachines = source["referenceMachines"];
	        this.productionIndex = source["productionIndex"];
	        this.machineId = source["machineId"];
	        this.machineCount = source["machineCount"];
	        this.pairedMachines = source["pairedMachines"];
	        this.rowMachines = source["rowMachines"];
	        this.singleMachines = source["singleMachines"];
	    }
	}
	export class DensityReport {
	    referenceSourceSha256?: string;
	    requested: string;
	    applied: boolean;
	    profileVersion: string;
	    blueprintSha256: string;
	    layoutEnvelopeArea: number;
	    productions: DensityProductionReport[];
	    verification: string;
	
	    static createFrom(source: any = {}) {
	        return new DensityReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.referenceSourceSha256 = source["referenceSourceSha256"];
	        this.requested = source["requested"];
	        this.applied = source["applied"];
	        this.profileVersion = source["profileVersion"];
	        this.blueprintSha256 = source["blueprintSha256"];
	        this.layoutEnvelopeArea = source["layoutEnvelopeArea"];
	        this.productions = this.convertValues(source["productions"], DensityProductionReport);
	        this.verification = source["verification"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PerformanceCollision {
	    rule: string;
	    invocations: number;
	    candidatePairs: number;
	    narrowPhaseChecks: number;
	
	    static createFrom(source: any = {}) {
	        return new PerformanceCollision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rule = source["rule"];
	        this.invocations = source["invocations"];
	        this.candidatePairs = source["candidatePairs"];
	        this.narrowPhaseChecks = source["narrowPhaseChecks"];
	    }
	}
	export class PerformanceRouting {
	    searchCalls: number;
	    cacheHits: number;
	    totalExpanded: number;
	    maxExpanded: number;
	    averageExpanded: number;
	    cacheHitRate: number;
	
	    static createFrom(source: any = {}) {
	        return new PerformanceRouting(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.searchCalls = source["searchCalls"];
	        this.cacheHits = source["cacheHits"];
	        this.totalExpanded = source["totalExpanded"];
	        this.maxExpanded = source["maxExpanded"];
	        this.averageExpanded = source["averageExpanded"];
	        this.cacheHitRate = source["cacheHitRate"];
	    }
	}
	export class PerformanceCandidates {
	    stage: string;
	    attempts: number;
	    maxGroupBudget: number;
	
	    static createFrom(source: any = {}) {
	        return new PerformanceCandidates(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stage = source["stage"];
	        this.attempts = source["attempts"];
	        this.maxGroupBudget = source["maxGroupBudget"];
	    }
	}
	export class PerformanceFlow {
	    nodeCount: number;
	    edgeCount: number;
	    sccCount: number;
	    cyclicSccCount: number;
	    laneCount: number;
	
	    static createFrom(source: any = {}) {
	        return new PerformanceFlow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nodeCount = source["nodeCount"];
	        this.edgeCount = source["edgeCount"];
	        this.sccCount = source["sccCount"];
	        this.cyclicSccCount = source["cyclicSccCount"];
	        this.laneCount = source["laneCount"];
	    }
	}
	export class PerformanceStage {
	    stage: string;
	    durationMs: number;
	    visits: number;
	
	    static createFrom(source: any = {}) {
	        return new PerformanceStage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stage = source["stage"];
	        this.durationMs = source["durationMs"];
	        this.visits = source["visits"];
	    }
	}
	export class PerformanceCandidate {
	    id: string;
	    durationMs: number;
	    stages: PerformanceStage[];
	    failed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PerformanceCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.durationMs = source["durationMs"];
	        this.stages = this.convertValues(source["stages"], PerformanceStage);
	        this.failed = source["failed"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GenerationPerformance {
	    candidateDeduplication?: candidates.Report;
	    candidateDetails: PerformanceCandidate[];
	    scope: string;
	    outcome: string;
	    totalDurationMs: number;
	    stages: PerformanceStage[];
	    flow: PerformanceFlow;
	    candidateStages: PerformanceCandidates[];
	    routing: PerformanceRouting;
	    collisions: PerformanceCollision[];
	    unmeasured: string[];
	
	    static createFrom(source: any = {}) {
	        return new GenerationPerformance(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.candidateDeduplication = this.convertValues(source["candidateDeduplication"], candidates.Report);
	        this.candidateDetails = this.convertValues(source["candidateDetails"], PerformanceCandidate);
	        this.scope = source["scope"];
	        this.outcome = source["outcome"];
	        this.totalDurationMs = source["totalDurationMs"];
	        this.stages = this.convertValues(source["stages"], PerformanceStage);
	        this.flow = this.convertValues(source["flow"], PerformanceFlow);
	        this.candidateStages = this.convertValues(source["candidateStages"], PerformanceCandidates);
	        this.routing = this.convertValues(source["routing"], PerformanceRouting);
	        this.collisions = this.convertValues(source["collisions"], PerformanceCollision);
	        this.unmeasured = source["unmeasured"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LayoutMetrics {
	    beltCount: number;
	    totalBeltLengthMeters: number;
	    envelopeArea: number;
	    envelopeAspectRatio: number;
	    shapeObjective: number;
	    footprintArea: number;
	    blankRatio: number;
	    internalBeltLength: number;
	    routeCrossings: number;
	    crossAreaConnections: number;
	    crossLayerConnections: number;
	    laneCount: number;
	    externalInputCount: number;
	    candidateBudget: number;
	    evaluatedCandidates: number;
	    rejectedCandidates: number;
	
	    static createFrom(source: any = {}) {
	        return new LayoutMetrics(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.beltCount = source["beltCount"];
	        this.totalBeltLengthMeters = source["totalBeltLengthMeters"];
	        this.envelopeArea = source["envelopeArea"];
	        this.envelopeAspectRatio = source["envelopeAspectRatio"];
	        this.shapeObjective = source["shapeObjective"];
	        this.footprintArea = source["footprintArea"];
	        this.blankRatio = source["blankRatio"];
	        this.internalBeltLength = source["internalBeltLength"];
	        this.routeCrossings = source["routeCrossings"];
	        this.crossAreaConnections = source["crossAreaConnections"];
	        this.crossLayerConnections = source["crossLayerConnections"];
	        this.laneCount = source["laneCount"];
	        this.externalInputCount = source["externalInputCount"];
	        this.candidateBudget = source["candidateBudget"];
	        this.evaluatedCandidates = source["evaluatedCandidates"];
	        this.rejectedCandidates = source["rejectedCandidates"];
	    }
	}
	export class LogisticsCheck {
	    ruleId: string;
	    status: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new LogisticsCheck(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ruleId = source["ruleId"];
	        this.status = source["status"];
	        this.message = source["message"];
	    }
	}
	export class SearchCandidateDiagnostic {
	    parentKey?: string;
	    key: string;
	    parameters: string;
	    scope: string;
	    stage: string;
	    status: string;
	    errorCode?: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new SearchCandidateDiagnostic(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.parentKey = source["parentKey"];
	        this.key = source["key"];
	        this.parameters = source["parameters"];
	        this.scope = source["scope"];
	        this.stage = source["stage"];
	        this.status = source["status"];
	        this.errorCode = source["errorCode"];
	        this.reason = source["reason"];
	    }
	}
	export class ProductionRateAnnotation {
	    productionIndex: number;
	    recipeId: number;
	    itemId: number;
	    direction: string;
	    machineCount: number;
	    buildingIndex: number;
	    plannedRatePerMinute: number;
	    plannedRatePerMinuteExact?: quant.ExactNumber;
	    plannedNetRatePerMinute: number;
	    plannedNetRatePerMinuteExact?: quant.ExactNumber;
	    configuredRatePerMinute: number;
	    configuredRatePerMinuteExact?: quant.ExactNumber;
	    displayedRatePerMinute: number;
	    basis: string;
	
	    static createFrom(source: any = {}) {
	        return new ProductionRateAnnotation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.productionIndex = source["productionIndex"];
	        this.recipeId = source["recipeId"];
	        this.itemId = source["itemId"];
	        this.direction = source["direction"];
	        this.machineCount = source["machineCount"];
	        this.buildingIndex = source["buildingIndex"];
	        this.plannedRatePerMinute = source["plannedRatePerMinute"];
	        this.plannedRatePerMinuteExact = this.convertValues(source["plannedRatePerMinuteExact"], quant.ExactNumber);
	        this.plannedNetRatePerMinute = source["plannedNetRatePerMinute"];
	        this.plannedNetRatePerMinuteExact = this.convertValues(source["plannedNetRatePerMinuteExact"], quant.ExactNumber);
	        this.configuredRatePerMinute = source["configuredRatePerMinute"];
	        this.configuredRatePerMinuteExact = this.convertValues(source["configuredRatePerMinuteExact"], quant.ExactNumber);
	        this.displayedRatePerMinute = source["displayedRatePerMinute"];
	        this.basis = source["basis"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TransportLane {
	    edgeId: string;
	    itemId: number;
	    sourceNodeId: string;
	    targetNodeId: string;
	    flowKind: string;
	    ratePerMinute: number;
	    ratePerMinuteExact?: quant.ExactNumber;
	    capacityPerMinute: number;
	    capacityPerMinuteExact?: quant.ExactNumber;
	    utilization: number;
	    utilizationExact?: quant.ExactNumber;
	    buildingIndices: number[];
	    internalConnected: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TransportLane(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.edgeId = source["edgeId"];
	        this.itemId = source["itemId"];
	        this.sourceNodeId = source["sourceNodeId"];
	        this.targetNodeId = source["targetNodeId"];
	        this.flowKind = source["flowKind"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.ratePerMinuteExact = this.convertValues(source["ratePerMinuteExact"], quant.ExactNumber);
	        this.capacityPerMinute = source["capacityPerMinute"];
	        this.capacityPerMinuteExact = this.convertValues(source["capacityPerMinuteExact"], quant.ExactNumber);
	        this.utilization = source["utilization"];
	        this.utilizationExact = this.convertValues(source["utilizationExact"], quant.ExactNumber);
	        this.buildingIndices = source["buildingIndices"];
	        this.internalConnected = source["internalConnected"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PacketBeltLoad {
	    buildingIndex: number;
	    itemId: number;
	    itemsPerMinute: number;
	    itemsPerMinuteExact?: quant.ExactNumber;
	    packetsPerMinute: number;
	    packetsPerMinuteExact?: quant.ExactNumber;
	    itemsPerPacket: number;
	
	    static createFrom(source: any = {}) {
	        return new PacketBeltLoad(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.buildingIndex = source["buildingIndex"];
	        this.itemId = source["itemId"];
	        this.itemsPerMinute = source["itemsPerMinute"];
	        this.itemsPerMinuteExact = this.convertValues(source["itemsPerMinuteExact"], quant.ExactNumber);
	        this.packetsPerMinute = source["packetsPerMinute"];
	        this.packetsPerMinuteExact = this.convertValues(source["packetsPerMinuteExact"], quant.ExactNumber);
	        this.itemsPerPacket = source["itemsPerPacket"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LogisticsSummary {
	    packetBelts?: PacketBeltLoad[];
	    flowGraphDigest: string;
	    beltLevel: number;
	    beltCapacityPerMinute: number;
	    beltCapacityPerMinuteExact?: quant.ExactNumber;
	    lanes: TransportLane[];
	    externalPorts: BoundaryPort[];
	    rateAnnotations?: ProductionRateAnnotation[];
	    checks: LogisticsCheck[];
	    metrics: LayoutMetrics;
	    searchCandidates?: SearchCandidateDiagnostic[];
	
	    static createFrom(source: any = {}) {
	        return new LogisticsSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packetBelts = this.convertValues(source["packetBelts"], PacketBeltLoad);
	        this.flowGraphDigest = source["flowGraphDigest"];
	        this.beltLevel = source["beltLevel"];
	        this.beltCapacityPerMinute = source["beltCapacityPerMinute"];
	        this.beltCapacityPerMinuteExact = this.convertValues(source["beltCapacityPerMinuteExact"], quant.ExactNumber);
	        this.lanes = this.convertValues(source["lanes"], TransportLane);
	        this.externalPorts = this.convertValues(source["externalPorts"], BoundaryPort);
	        this.rateAnnotations = this.convertValues(source["rateAnnotations"], ProductionRateAnnotation);
	        this.checks = this.convertValues(source["checks"], LogisticsCheck);
	        this.metrics = this.convertValues(source["metrics"], LayoutMetrics);
	        this.searchCandidates = this.convertValues(source["searchCandidates"], SearchCandidateDiagnostic);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	
	
	
	
	
	export class ProductionBinding {
	    machineIndices?: number[];
	    productionIndex: number;
	    buildingIndices: number[];
	
	    static createFrom(source: any = {}) {
	        return new ProductionBinding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.machineIndices = source["machineIndices"];
	        this.productionIndex = source["productionIndex"];
	        this.buildingIndices = source["buildingIndices"];
	    }
	}
	
	export class Progress {
	    candidateSequence?: number;
	    snapshotRevision?: number;
	    chunkIndex?: number;
	    chunkCount?: number;
	    candidates?: CandidatePreviewPlan[];
	    candidateId?: string;
	    candidateOrdinal?: number;
	    candidateStatus?: string;
	    winnerCandidateId?: string;
	    taskId?: string;
	    protocolVersion: number;
	    kind: string;
	    sequence: number;
	    stage: string;
	    message: string;
	    detail?: string;
	    current: number;
	    total: number;
	    coordinateSystem?: string;
	    previewBatch?: BuildingBatch;
	    buildingCount?: number;
	    batchCount?: number;
	    operations?: preview.Operation[];
	    areas?: preview.Area[];
	    primaryAreaIndex?: number;
	
	    static createFrom(source: any = {}) {
	        return new Progress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.candidateSequence = source["candidateSequence"];
	        this.snapshotRevision = source["snapshotRevision"];
	        this.chunkIndex = source["chunkIndex"];
	        this.chunkCount = source["chunkCount"];
	        this.candidates = this.convertValues(source["candidates"], CandidatePreviewPlan);
	        this.candidateId = source["candidateId"];
	        this.candidateOrdinal = source["candidateOrdinal"];
	        this.candidateStatus = source["candidateStatus"];
	        this.winnerCandidateId = source["winnerCandidateId"];
	        this.taskId = source["taskId"];
	        this.protocolVersion = source["protocolVersion"];
	        this.kind = source["kind"];
	        this.sequence = source["sequence"];
	        this.stage = source["stage"];
	        this.message = source["message"];
	        this.detail = source["detail"];
	        this.current = source["current"];
	        this.total = source["total"];
	        this.coordinateSystem = source["coordinateSystem"];
	        this.previewBatch = this.convertValues(source["previewBatch"], BuildingBatch);
	        this.buildingCount = source["buildingCount"];
	        this.batchCount = source["batchCount"];
	        this.operations = this.convertValues(source["operations"], preview.Operation);
	        this.areas = this.convertValues(source["areas"], preview.Area);
	        this.primaryAreaIndex = source["primaryAreaIndex"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SurfaceLayout {
	    latitudeZone?: string;
	    mode: string;
	    gridSegment: number;
	    latitudeGridIndex: number;
	    expandAdjacent: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SurfaceLayout(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.latitudeZone = source["latitudeZone"];
	        this.mode = source["mode"];
	        this.gridSegment = source["gridSegment"];
	        this.latitudeGridIndex = source["latitudeGridIndex"];
	        this.expandAdjacent = source["expandAdjacent"];
	    }
	}
	export class Setting {
	    maxMachineInALine: number;
	    beltLv: number;
	    inserterLv: number;
	    maxLays: number;
	    needPower?: boolean;
	    enableFlowMonitor: boolean;
	    stationInputPilerLevel?: number;
	    requestStationWarpers?: boolean;
	    enableIntermediateBuffer: boolean;
	    beltSpeed: number;
	    smelterMaxCount: number;
	    workbenchMaxCount: number;
	    refineryMaxCount: number;
	    chemicalMaxCount: number;
	    colliderMaxCount: number;
	    matrixMaxCount: number;
	    mergeType: number;
	    blockWidthLimit: number;
	    localStationHitRadius: number;
	    useMixed: boolean;
	    mix2?: boolean;
	    smelterOtherSpace: number;
	    workbenchOtherSpace: number;
	    refineryOtherSpace: number;
	    chemicalOtherSpace: number;
	    colliderOtherSpace: number;
	    matrixOtherSpace: number;
	    needCoaterNet: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Setting(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.maxMachineInALine = source["maxMachineInALine"];
	        this.beltLv = source["beltLv"];
	        this.inserterLv = source["inserterLv"];
	        this.maxLays = source["maxLays"];
	        this.needPower = source["needPower"];
	        this.enableFlowMonitor = source["enableFlowMonitor"];
	        this.stationInputPilerLevel = source["stationInputPilerLevel"];
	        this.requestStationWarpers = source["requestStationWarpers"];
	        this.enableIntermediateBuffer = source["enableIntermediateBuffer"];
	        this.beltSpeed = source["beltSpeed"];
	        this.smelterMaxCount = source["smelterMaxCount"];
	        this.workbenchMaxCount = source["workbenchMaxCount"];
	        this.refineryMaxCount = source["refineryMaxCount"];
	        this.chemicalMaxCount = source["chemicalMaxCount"];
	        this.colliderMaxCount = source["colliderMaxCount"];
	        this.matrixMaxCount = source["matrixMaxCount"];
	        this.mergeType = source["mergeType"];
	        this.blockWidthLimit = source["blockWidthLimit"];
	        this.localStationHitRadius = source["localStationHitRadius"];
	        this.useMixed = source["useMixed"];
	        this.mix2 = source["mix2"];
	        this.smelterOtherSpace = source["smelterOtherSpace"];
	        this.workbenchOtherSpace = source["workbenchOtherSpace"];
	        this.refineryOtherSpace = source["refineryOtherSpace"];
	        this.chemicalOtherSpace = source["chemicalOtherSpace"];
	        this.colliderOtherSpace = source["colliderOtherSpace"];
	        this.matrixOtherSpace = source["matrixOtherSpace"];
	        this.needCoaterNet = source["needCoaterNet"];
	    }
	}
	export class Request {
	    candidateConcurrency?: number;
	    previewProtocolVersion?: number;
	    emitPreviewDeltas?: boolean;
	    taskId?: string;
	    emitBlueprintProgress?: boolean;
	    collectPerformance?: boolean;
	    plan: quant.Result;
	    mode: number;
	    density?: string;
	    setting: Setting;
	    name: string;
	    surfaceLayout?: SurfaceLayout;
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.candidateConcurrency = source["candidateConcurrency"];
	        this.previewProtocolVersion = source["previewProtocolVersion"];
	        this.emitPreviewDeltas = source["emitPreviewDeltas"];
	        this.taskId = source["taskId"];
	        this.emitBlueprintProgress = source["emitBlueprintProgress"];
	        this.collectPerformance = source["collectPerformance"];
	        this.plan = this.convertValues(source["plan"], quant.Result);
	        this.mode = source["mode"];
	        this.density = source["density"];
	        this.setting = this.convertValues(source["setting"], Setting);
	        this.name = source["name"];
	        this.surfaceLayout = this.convertValues(source["surfaceLayout"], SurfaceLayout);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RuleProfile {
	    version: string;
	    gameVersion: string;
	    steamBuildId: string;
	    assemblySha256: string;
	    resourcesSha256: string;
	
	    static createFrom(source: any = {}) {
	        return new RuleProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.gameVersion = source["gameVersion"];
	        this.steamBuildId = source["steamBuildId"];
	        this.assemblySha256 = source["assemblySha256"];
	        this.resourcesSha256 = source["resourcesSha256"];
	    }
	}
	export class RuleAudit {
	    profile: RuleProfile;
	    quantDataVersion: string;
	    coordinateSpace: string;
	    coverage: string;
	    checks: LogisticsCheck[];
	    powerNetworkCount: number;
	    unverified: string[];
	
	    static createFrom(source: any = {}) {
	        return new RuleAudit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile = this.convertValues(source["profile"], RuleProfile);
	        this.quantDataVersion = source["quantDataVersion"];
	        this.coordinateSpace = source["coordinateSpace"];
	        this.coverage = source["coverage"];
	        this.checks = this.convertValues(source["checks"], LogisticsCheck);
	        this.powerNetworkCount = source["powerNetworkCount"];
	        this.unverified = source["unverified"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SurfaceBandPlan {
	    areaIndex: number;
	    minLatitudeGrid: number;
	    maxLatitudeGrid: number;
	    longitudeSegments: number;
	    buildingCount: number;
	
	    static createFrom(source: any = {}) {
	        return new SurfaceBandPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.areaIndex = source["areaIndex"];
	        this.minLatitudeGrid = source["minLatitudeGrid"];
	        this.maxLatitudeGrid = source["maxLatitudeGrid"];
	        this.longitudeSegments = source["longitudeSegments"];
	        this.buildingCount = source["buildingCount"];
	    }
	}
	export class SurfacePlan {
	    latitudeZone?: string;
	    latitudeZoneLabel?: string;
	    placementHint?: string;
	    safeLatitudeMinDegrees?: number;
	    safeLatitudeMaxDegrees?: number;
	    anchorLatitudeGrid: number;
	    primaryAreaIndex: number;
	    bands: SurfaceBandPlan[];
	    mode: string;
	    gridSegment: number;
	    preferredLatitudeGrid: number;
	    selectedLatitudeGrid: number;
	    latitudeDegrees: number;
	    longitudeSegments: number;
	    ringGridCells: number;
	    layoutWidth: number;
	    layoutHeight: number;
	    shiftedGridRows: number;
	    machineFootprintsChecked: boolean;
	    beltConnectionsChecked: boolean;
	    staticCollidersChecked: boolean;
	    colliderGameVersion: string;
	    collisionCoverage: string;
	    placementStatus: string;
	
	    static createFrom(source: any = {}) {
	        return new SurfacePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.latitudeZone = source["latitudeZone"];
	        this.latitudeZoneLabel = source["latitudeZoneLabel"];
	        this.placementHint = source["placementHint"];
	        this.safeLatitudeMinDegrees = source["safeLatitudeMinDegrees"];
	        this.safeLatitudeMaxDegrees = source["safeLatitudeMaxDegrees"];
	        this.anchorLatitudeGrid = source["anchorLatitudeGrid"];
	        this.primaryAreaIndex = source["primaryAreaIndex"];
	        this.bands = this.convertValues(source["bands"], SurfaceBandPlan);
	        this.mode = source["mode"];
	        this.gridSegment = source["gridSegment"];
	        this.preferredLatitudeGrid = source["preferredLatitudeGrid"];
	        this.selectedLatitudeGrid = source["selectedLatitudeGrid"];
	        this.latitudeDegrees = source["latitudeDegrees"];
	        this.longitudeSegments = source["longitudeSegments"];
	        this.ringGridCells = source["ringGridCells"];
	        this.layoutWidth = source["layoutWidth"];
	        this.layoutHeight = source["layoutHeight"];
	        this.shiftedGridRows = source["shiftedGridRows"];
	        this.machineFootprintsChecked = source["machineFootprintsChecked"];
	        this.beltConnectionsChecked = source["beltConnectionsChecked"];
	        this.staticCollidersChecked = source["staticCollidersChecked"];
	        this.colliderGameVersion = source["colliderGameVersion"];
	        this.collisionCoverage = source["collisionCoverage"];
	        this.placementStatus = source["placementStatus"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Zone {
	    key: string;
	    targetItemId: number;
	    productionIndices: number[];
	    minX: number;
	    minY: number;
	    maxX: number;
	    maxY: number;
	
	    static createFrom(source: any = {}) {
	        return new Zone(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.targetItemId = source["targetItemId"];
	        this.productionIndices = source["productionIndices"];
	        this.minX = source["minX"];
	        this.minY = source["minY"];
	        this.maxX = source["maxX"];
	        this.maxY = source["maxY"];
	    }
	}
	export class Result {
	    candidateDeduplication?: candidates.Report;
	    statistics?: statistics.Report;
	    winnerCandidateId?: string;
	    densityReport?: DensityReport;
	    blueprintRef?: string;
	    blueprintLength?: number;
	    blueprint: string;
	    buildingCount: number;
	    areas: number;
	    warnings: string[];
	    sourcePlanId: string;
	    bindings: ProductionBinding[];
	    sharedBuildingIndices: number[];
	    zones: Zone[];
	    surfacePlan?: SurfacePlan;
	    logisticsSummary?: LogisticsSummary;
	    ruleAudit?: RuleAudit;
	    performance?: GenerationPerformance;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.candidateDeduplication = this.convertValues(source["candidateDeduplication"], candidates.Report);
	        this.statistics = this.convertValues(source["statistics"], statistics.Report);
	        this.winnerCandidateId = source["winnerCandidateId"];
	        this.densityReport = this.convertValues(source["densityReport"], DensityReport);
	        this.blueprintRef = source["blueprintRef"];
	        this.blueprintLength = source["blueprintLength"];
	        this.blueprint = source["blueprint"];
	        this.buildingCount = source["buildingCount"];
	        this.areas = source["areas"];
	        this.warnings = source["warnings"];
	        this.sourcePlanId = source["sourcePlanId"];
	        this.bindings = this.convertValues(source["bindings"], ProductionBinding);
	        this.sharedBuildingIndices = source["sharedBuildingIndices"];
	        this.zones = this.convertValues(source["zones"], Zone);
	        this.surfacePlan = this.convertValues(source["surfacePlan"], SurfacePlan);
	        this.logisticsSummary = this.convertValues(source["logisticsSummary"], LogisticsSummary);
	        this.ruleAudit = this.convertValues(source["ruleAudit"], RuleAudit);
	        this.performance = this.convertValues(source["performance"], GenerationPerformance);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	
	
	
	
	

}

export namespace candidates {
	
	export class Counts {
	    requested: number;
	    executed: number;
	    reused: number;
	    uncached: number;
	
	    static createFrom(source: any = {}) {
	        return new Counts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.requested = source["requested"];
	        this.executed = source["executed"];
	        this.reused = source["reused"];
	        this.uncached = source["uncached"];
	    }
	}
	export class Stage {
	    scope: string;
	    proposed: number;
	    unique: number;
	    skipped: number;
	    inactiveModifiers: number;
	
	    static createFrom(source: any = {}) {
	        return new Stage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scope = source["scope"];
	        this.proposed = source["proposed"];
	        this.unique = source["unique"];
	        this.skipped = source["skipped"];
	        this.inactiveModifiers = source["inactiveModifiers"];
	    }
	}
	export class Report {
	    stages: Stage[];
	    proposed: number;
	    unique: number;
	    skipped: number;
	    inactiveModifiers: number;
	    finalRules: Counts;
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stages = this.convertValues(source["stages"], Stage);
	        this.proposed = source["proposed"];
	        this.unique = source["unique"];
	        this.skipped = source["skipped"];
	        this.inactiveModifiers = source["inactiveModifiers"];
	        this.finalRules = this.convertValues(source["finalRules"], Counts);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace chronicle {
	
	export class CommitRecord {
	    sha: string;
	    date: string;
	    timestamp: string;
	    authorName: string;
	    authorEmail: string;
	    authorLogin?: string;
	    authorAvatar?: string;
	    authorUrl?: string;
	    subject: string;
	    body?: string;
	    parentCount: number;
	
	    static createFrom(source: any = {}) {
	        return new CommitRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sha = source["sha"];
	        this.date = source["date"];
	        this.timestamp = source["timestamp"];
	        this.authorName = source["authorName"];
	        this.authorEmail = source["authorEmail"];
	        this.authorLogin = source["authorLogin"];
	        this.authorAvatar = source["authorAvatar"];
	        this.authorUrl = source["authorUrl"];
	        this.subject = source["subject"];
	        this.body = source["body"];
	        this.parentCount = source["parentCount"];
	    }
	}
	export class ContributorRecord {
	    id: string;
	    login?: string;
	    name: string;
	    emails?: string[];
	    aliases?: string[];
	    avatarUrl?: string;
	    avatarDataUri?: string;
	    profileUrl?: string;
	    bio?: string;
	    role?: string;
	    focusModules?: string[];
	    commitCount: number;
	    firstCommitDate?: string;
	    lastCommitDate?: string;
	    autoGenerated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ContributorRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.login = source["login"];
	        this.name = source["name"];
	        this.emails = source["emails"];
	        this.aliases = source["aliases"];
	        this.avatarUrl = source["avatarUrl"];
	        this.avatarDataUri = source["avatarDataUri"];
	        this.profileUrl = source["profileUrl"];
	        this.bio = source["bio"];
	        this.role = source["role"];
	        this.focusModules = source["focusModules"];
	        this.commitCount = source["commitCount"];
	        this.firstCommitDate = source["firstCommitDate"];
	        this.lastCommitDate = source["lastCommitDate"];
	        this.autoGenerated = source["autoGenerated"];
	    }
	}
	export class TagRecord {
	    name: string;
	    sha: string;
	    date: string;
	
	    static createFrom(source: any = {}) {
	        return new TagRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.sha = source["sha"];
	        this.date = source["date"];
	    }
	}
	export class Snapshot {
	    owner: string;
	    repo: string;
	    branch: string;
	    source: string;
	    generatedAt: string;
	    latestSha: string;
	    totalCommits: number;
	    commits: CommitRecord[];
	    tags: TagRecord[];
	    contributors?: ContributorRecord[];
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.repo = source["repo"];
	        this.branch = source["branch"];
	        this.source = source["source"];
	        this.generatedAt = source["generatedAt"];
	        this.latestSha = source["latestSha"];
	        this.totalCommits = source["totalCommits"];
	        this.commits = this.convertValues(source["commits"], CommitRecord);
	        this.tags = this.convertValues(source["tags"], TagRecord);
	        this.contributors = this.convertValues(source["contributors"], ContributorRecord);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SyncResult {
	    snapshot?: Snapshot;
	    source: string;
	    updated: boolean;
	    message?: string;
	
	    static createFrom(source: any = {}) {
	        return new SyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.snapshot = this.convertValues(source["snapshot"], Snapshot);
	        this.source = source["source"];
	        this.updated = source["updated"];
	        this.message = source["message"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace cocreator {
	
	export class CoCreatorAssignedRoleDTO {
	    authorityId: number;
	    authorityName: string;
	
	    static createFrom(source: any = {}) {
	        return new CoCreatorAssignedRoleDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authorityId = source["authorityId"];
	        this.authorityName = source["authorityName"];
	    }
	}
	export class CoCreatorMembershipDTO {
	    status: string;
	    titleCode: string;
	    directions: string[];
	    privileges: string[];
	    assignedRoles: CoCreatorAssignedRoleDTO[];
	    grantedAt: string;
	    quotaLimitBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new CoCreatorMembershipDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.titleCode = source["titleCode"];
	        this.directions = source["directions"];
	        this.privileges = source["privileges"];
	        this.assignedRoles = this.convertValues(source["assignedRoles"], CoCreatorAssignedRoleDTO);
	        this.grantedAt = source["grantedAt"];
	        this.quotaLimitBytes = source["quotaLimitBytes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CoCreatorSocialLinkDTO {
	    platform: string;
	    label: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new CoCreatorSocialLinkDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.platform = source["platform"];
	        this.label = source["label"];
	        this.url = source["url"];
	    }
	}
	export class CoCreatorProjectDTO {
	    kind: string;
	    name: string;
	    url: string;
	    summary?: string;
	    repoSlug?: string;
	    badge?: string;
	
	    static createFrom(source: any = {}) {
	        return new CoCreatorProjectDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.url = source["url"];
	        this.summary = source["summary"];
	        this.repoSlug = source["repoSlug"];
	        this.badge = source["badge"];
	    }
	}
	export class CoCreatorProfileDTO {
	    tagline: string;
	    bio: string;
	    specialtyTags: string[];
	    projects: CoCreatorProjectDTO[];
	    socialLinks: CoCreatorSocialLinkDTO[];
	    pinnedPostIds: number[];
	    accentTheme: string;
	
	    static createFrom(source: any = {}) {
	        return new CoCreatorProfileDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tagline = source["tagline"];
	        this.bio = source["bio"];
	        this.specialtyTags = source["specialtyTags"];
	        this.projects = this.convertValues(source["projects"], CoCreatorProjectDTO);
	        this.socialLinks = this.convertValues(source["socialLinks"], CoCreatorSocialLinkDTO);
	        this.pinnedPostIds = source["pinnedPostIds"];
	        this.accentTheme = source["accentTheme"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class CoCreatorStateDTO {
	    membership?: CoCreatorMembershipDTO;
	    profile?: CoCreatorProfileDTO;
	    governanceCapabilities?: community.GovernanceCapabilities;
	    muteStatus?: community.MuteStatus;
	
	    static createFrom(source: any = {}) {
	        return new CoCreatorStateDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.membership = this.convertValues(source["membership"], CoCreatorMembershipDTO);
	        this.profile = this.convertValues(source["profile"], CoCreatorProfileDTO);
	        this.governanceCapabilities = this.convertValues(source["governanceCapabilities"], community.GovernanceCapabilities);
	        this.muteStatus = this.convertValues(source["muteStatus"], community.MuteStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class UpdateCoCreatorProfileRequest {
	    tagline: string;
	    bio: string;
	    specialtyTags: string[];
	    projects: CoCreatorProjectDTO[];
	    socialLinks: CoCreatorSocialLinkDTO[];
	    pinnedPostIds: number[];
	    accentTheme: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateCoCreatorProfileRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tagline = source["tagline"];
	        this.bio = source["bio"];
	        this.specialtyTags = source["specialtyTags"];
	        this.projects = this.convertValues(source["projects"], CoCreatorProjectDTO);
	        this.socialLinks = this.convertValues(source["socialLinks"], CoCreatorSocialLinkDTO);
	        this.pinnedPostIds = source["pinnedPostIds"];
	        this.accentTheme = source["accentTheme"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace community {
	
	export class ActivityActionRequest {
	    revision: string;
	    actionId: string;
	    requestId: string;
	    values: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new ActivityActionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.actionId = source["actionId"];
	        this.requestId = source["requestId"];
	        this.values = source["values"];
	    }
	}
	export class ActivityPageDTO {
	    id: number;
	    slug: string;
	    title: string;
	    subtitle: string;
	    badge: string;
	    coverImageUrl: string;
	    status: string;
	    effectiveStatus: string;
	    publicVisible: boolean;
	    startsAt?: string;
	    endsAt?: string;
	    publishedAt?: string;
	    sanitizedHtml: string;
	    compiledCss: string;
	    styleVersion: string;
	    meta: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new ActivityPageDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.slug = source["slug"];
	        this.title = source["title"];
	        this.subtitle = source["subtitle"];
	        this.badge = source["badge"];
	        this.coverImageUrl = source["coverImageUrl"];
	        this.status = source["status"];
	        this.effectiveStatus = source["effectiveStatus"];
	        this.publicVisible = source["publicVisible"];
	        this.startsAt = source["startsAt"];
	        this.endsAt = source["endsAt"];
	        this.publishedAt = source["publishedAt"];
	        this.sanitizedHtml = source["sanitizedHtml"];
	        this.compiledCss = source["compiledCss"];
	        this.styleVersion = source["styleVersion"];
	        this.meta = source["meta"];
	    }
	}
	export class ActivityActionResult {
	    page: ActivityPageDTO;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ActivityActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = this.convertValues(source["page"], ActivityPageDTO);
	        this.message = source["message"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class AuthorGovernanceTarget {
	    userId: number;
	    enable: number;
	    muted: boolean;
	    permanentMute: boolean;
	    mutedUntil?: string;
	    muteReason?: string;
	    muteActorName?: string;
	    canMute: boolean;
	    canBan: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AuthorGovernanceTarget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.userId = source["userId"];
	        this.enable = source["enable"];
	        this.muted = source["muted"];
	        this.permanentMute = source["permanentMute"];
	        this.mutedUntil = source["mutedUntil"];
	        this.muteReason = source["muteReason"];
	        this.muteActorName = source["muteActorName"];
	        this.canMute = source["canMute"];
	        this.canBan = source["canBan"];
	    }
	}
	export class BannerAction {
	    type: string;
	    postId?: number;
	    announcementId?: string;
	    activitySlug?: string;
	    url?: string;
	
	    static createFrom(source: any = {}) {
	        return new BannerAction(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.postId = source["postId"];
	        this.announcementId = source["announcementId"];
	        this.activitySlug = source["activitySlug"];
	        this.url = source["url"];
	    }
	}
	export class BannerItem {
	    id: number;
	    kind: string;
	    title: string;
	    subtitle: string;
	    imageUrl: string;
	    publishedAt: string;
	    startsAt?: string;
	    endsAt?: string;
	    action: BannerAction;
	
	    static createFrom(source: any = {}) {
	        return new BannerItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.subtitle = source["subtitle"];
	        this.imageUrl = source["imageUrl"];
	        this.publishedAt = source["publishedAt"];
	        this.startsAt = source["startsAt"];
	        this.endsAt = source["endsAt"];
	        this.action = this.convertValues(source["action"], BannerAction);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BannerListResult {
	    snapshotAgeMs: number;
	    serverTime: string;
	    nextChangeAt?: string;
	    items: BannerItem[];
	
	    static createFrom(source: any = {}) {
	        return new BannerListResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.snapshotAgeMs = source["snapshotAgeMs"];
	        this.serverTime = source["serverTime"];
	        this.nextChangeAt = source["nextChangeAt"];
	        this.items = this.convertValues(source["items"], BannerItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BannerRequest {
	    sessionKey: string;
	    force?: boolean;
	    snapshotOnly?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BannerRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.force = source["force"];
	        this.snapshotOnly = source["snapshotOnly"];
	    }
	}
	export class GovernanceCapabilities {
	    canFeaturePost: boolean;
	    canHideContent: boolean;
	    canWithdrawReply: boolean;
	    canMuteUser: boolean;
	    canBanUser: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GovernanceCapabilities(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.canFeaturePost = source["canFeaturePost"];
	        this.canHideContent = source["canHideContent"];
	        this.canWithdrawReply = source["canWithdrawReply"];
	        this.canMuteUser = source["canMuteUser"];
	        this.canBanUser = source["canBanUser"];
	    }
	}
	export class MuteStatus {
	    muted: boolean;
	    permanent: boolean;
	    expiresAt?: string;
	    reason?: string;
	    actorName?: string;
	
	    static createFrom(source: any = {}) {
	        return new MuteStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.muted = source["muted"];
	        this.permanent = source["permanent"];
	        this.expiresAt = source["expiresAt"];
	        this.reason = source["reason"];
	        this.actorName = source["actorName"];
	    }
	}
	export class TitleBadge {
	    code: string;
	    name: string;
	    category: string;
	    style: string;
	    icon?: string;
	    description?: string;
	    grantedAt?: string;
	    coverImage?: string;
	    ornamentImage?: string;
	    ornamentPosition?: string;
	
	    static createFrom(source: any = {}) {
	        return new TitleBadge(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.style = source["style"];
	        this.icon = source["icon"];
	        this.description = source["description"];
	        this.grantedAt = source["grantedAt"];
	        this.coverImage = source["coverImage"];
	        this.ornamentImage = source["ornamentImage"];
	        this.ornamentPosition = source["ornamentPosition"];
	    }
	}
	export class UserGovernanceActionDTO {
	    id: number;
	    action: string;
	    actorId: number;
	    actorName: string;
	    authorityId: number;
	    authorityName?: string;
	    reason: string;
	    createdAt: string;
	    expiresAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new UserGovernanceActionDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.action = source["action"];
	        this.actorId = source["actorId"];
	        this.actorName = source["actorName"];
	        this.authorityId = source["authorityId"];
	        this.authorityName = source["authorityName"];
	        this.reason = source["reason"];
	        this.createdAt = source["createdAt"];
	        this.expiresAt = source["expiresAt"];
	    }
	}
	export class UserGovernanceStatusDTO {
	    userId: number;
	    enable: number;
	    muted: boolean;
	    permanentMute: boolean;
	    mutedUntil?: string;
	    muteReason?: string;
	    muteActorName?: string;
	    canMute: boolean;
	    canBan: boolean;
	    muteStatus: MuteStatus;
	    history: UserGovernanceActionDTO[];
	
	    static createFrom(source: any = {}) {
	        return new UserGovernanceStatusDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.userId = source["userId"];
	        this.enable = source["enable"];
	        this.muted = source["muted"];
	        this.permanentMute = source["permanentMute"];
	        this.mutedUntil = source["mutedUntil"];
	        this.muteReason = source["muteReason"];
	        this.muteActorName = source["muteActorName"];
	        this.canMute = source["canMute"];
	        this.canBan = source["canBan"];
	        this.muteStatus = this.convertValues(source["muteStatus"], MuteStatus);
	        this.history = this.convertValues(source["history"], UserGovernanceActionDTO);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace contract {
	
	export class BepInExStatus {
	    gameDir: string;
	    installed: boolean;
	    bepInExDir: string;
	    missingFiles: string[];
	    coreExists: boolean;
	    preloaderExists: boolean;
	    winHTTPExists: boolean;
	    doorstopExists: boolean;
	    doorstopValid: boolean;
	    installedVersion: string;
	
	    static createFrom(source: any = {}) {
	        return new BepInExStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gameDir = source["gameDir"];
	        this.installed = source["installed"];
	        this.bepInExDir = source["bepInExDir"];
	        this.missingFiles = source["missingFiles"];
	        this.coreExists = source["coreExists"];
	        this.preloaderExists = source["preloaderExists"];
	        this.winHTTPExists = source["winHTTPExists"];
	        this.doorstopExists = source["doorstopExists"];
	        this.doorstopValid = source["doorstopValid"];
	        this.installedVersion = source["installedVersion"];
	    }
	}
	export class BepInExPackage {
	    owner: string;
	    name: string;
	    fullName: string;
	    version: string;
	    downloadUrl: string;
	    dependencies: string[];
	
	    static createFrom(source: any = {}) {
	        return new BepInExPackage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.name = source["name"];
	        this.fullName = source["fullName"];
	        this.version = source["version"];
	        this.downloadUrl = source["downloadUrl"];
	        this.dependencies = source["dependencies"];
	    }
	}
	export class BepInExInstallResult {
	    gameDir: string;
	    bufferDir: string;
	    installed: boolean;
	    skipped: boolean;
	    message: string;
	    package?: BepInExPackage;
	    zipPath?: string;
	    extractPath?: string;
	    status: BepInExStatus;
	
	    static createFrom(source: any = {}) {
	        return new BepInExInstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gameDir = source["gameDir"];
	        this.bufferDir = source["bufferDir"];
	        this.installed = source["installed"];
	        this.skipped = source["skipped"];
	        this.message = source["message"];
	        this.package = this.convertValues(source["package"], BepInExPackage);
	        this.zipPath = source["zipPath"];
	        this.extractPath = source["extractPath"];
	        this.status = this.convertValues(source["status"], BepInExStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class BepInExUninstallResult {
	    gameDir: string;
	    removed: boolean;
	    skipped: boolean;
	    message: string;
	    removedPaths: string[];
	    status: BepInExStatus;
	
	    static createFrom(source: any = {}) {
	        return new BepInExUninstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gameDir = source["gameDir"];
	        this.removed = source["removed"];
	        this.skipped = source["skipped"];
	        this.message = source["message"];
	        this.removedPaths = source["removedPaths"];
	        this.status = this.convertValues(source["status"], BepInExStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DependencyInstallResult {
	    key: string;
	    name: string;
	    version: string;
	    pluginDir: string;
	    zipPath: string;
	    installed: boolean;
	    removed: boolean;
	    skipped: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new DependencyInstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.pluginDir = source["pluginDir"];
	        this.zipPath = source["zipPath"];
	        this.installed = source["installed"];
	        this.removed = source["removed"];
	        this.skipped = source["skipped"];
	        this.message = source["message"];
	    }
	}
	export class HeadlessArchiveOption {
	    name: string;
	    sizeBytes: number;
	    lastModifiedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessArchiveOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.sizeBytes = source["sizeBytes"];
	        this.lastModifiedAt = source["lastModifiedAt"];
	    }
	}
	export class HeadlessDependencyStatus {
	    id: string;
	    name: string;
	    folder: string;
	    installedVersion: string;
	    description: string;
	    function: string;
	    source: string;
	    pluginDir: string;
	    manifestPath: string;
	    installed: boolean;
	    missingFiles: string[];
	
	    static createFrom(source: any = {}) {
	        return new HeadlessDependencyStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.folder = source["folder"];
	        this.installedVersion = source["installedVersion"];
	        this.description = source["description"];
	        this.function = source["function"];
	        this.source = source["source"];
	        this.pluginDir = source["pluginDir"];
	        this.manifestPath = source["manifestPath"];
	        this.installed = source["installed"];
	        this.missingFiles = source["missingFiles"];
	    }
	}
	export class HeadlessNetworkSample {
	    label: string;
	    capturedAtUnix: number;
	    uploadMBps: number;
	    downloadMBps: number;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessNetworkSample(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.capturedAtUnix = source["capturedAtUnix"];
	        this.uploadMBps = source["uploadMBps"];
	        this.downloadMBps = source["downloadMBps"];
	    }
	}
	export class HeadlessNetworkStatus {
	    valid: boolean;
	    uploadBytesPerSecond: number;
	    downloadBytesPerSecond: number;
	    uploadMBps: number;
	    downloadMBps: number;
	    uploadPeakMBps: number;
	    downloadPeakMBps: number;
	    sampleWindowSeconds: number;
	    samples: HeadlessNetworkSample[];
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessNetworkStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.valid = source["valid"];
	        this.uploadBytesPerSecond = source["uploadBytesPerSecond"];
	        this.downloadBytesPerSecond = source["downloadBytesPerSecond"];
	        this.uploadMBps = source["uploadMBps"];
	        this.downloadMBps = source["downloadMBps"];
	        this.uploadPeakMBps = source["uploadPeakMBps"];
	        this.downloadPeakMBps = source["downloadPeakMBps"];
	        this.sampleWindowSeconds = source["sampleWindowSeconds"];
	        this.samples = this.convertValues(source["samples"], HeadlessNetworkSample);
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HeadlessEnvironmentStatus {
	    uptimeSeconds: number;
	    gameDir: string;
	    pluginRoot: string;
	    bepInExStatus: BepInExStatus;
	    dependencies: HeadlessDependencyStatus[];
	    nebulaReady: boolean;
	    steamAppIdPath: string;
	    steamAppIdExists: boolean;
	    steamAppIdValid: boolean;
	    hostPort: number;
	    nebulaConfigPath: string;
	    serverArchive: string;
	    processRunning: boolean;
	    processId: number;
	    tcpListening: boolean;
	    udpListening: boolean;
	    portListening: boolean;
	    startCommand: string[];
	    startCommandText: string;
	    bepInExLogPath: string;
	    outputLogPath: string;
	    network: HeadlessNetworkStatus;
	    issues: string[];
	    ready: boolean;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessEnvironmentStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uptimeSeconds = source["uptimeSeconds"];
	        this.gameDir = source["gameDir"];
	        this.pluginRoot = source["pluginRoot"];
	        this.bepInExStatus = this.convertValues(source["bepInExStatus"], BepInExStatus);
	        this.dependencies = this.convertValues(source["dependencies"], HeadlessDependencyStatus);
	        this.nebulaReady = source["nebulaReady"];
	        this.steamAppIdPath = source["steamAppIdPath"];
	        this.steamAppIdExists = source["steamAppIdExists"];
	        this.steamAppIdValid = source["steamAppIdValid"];
	        this.hostPort = source["hostPort"];
	        this.nebulaConfigPath = source["nebulaConfigPath"];
	        this.serverArchive = source["serverArchive"];
	        this.processRunning = source["processRunning"];
	        this.processId = source["processId"];
	        this.tcpListening = source["tcpListening"];
	        this.udpListening = source["udpListening"];
	        this.portListening = source["portListening"];
	        this.startCommand = source["startCommand"];
	        this.startCommandText = source["startCommandText"];
	        this.bepInExLogPath = source["bepInExLogPath"];
	        this.outputLogPath = source["outputLogPath"];
	        this.network = this.convertValues(source["network"], HeadlessNetworkStatus);
	        this.issues = source["issues"];
	        this.ready = source["ready"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HeadlessLogLine {
	    level: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessLogLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.content = source["content"];
	    }
	}
	export class HeadlessLogSnapshot {
	    path: string;
	    exists: boolean;
	    updatedAt: string;
	    truncated: boolean;
	    lines: HeadlessLogLine[];
	
	    static createFrom(source: any = {}) {
	        return new HeadlessLogSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.exists = source["exists"];
	        this.updatedAt = source["updatedAt"];
	        this.truncated = source["truncated"];
	        this.lines = this.convertValues(source["lines"], HeadlessLogLine);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class HeadlessPrepareResult {
	    gameDir: string;
	    changed: boolean;
	    message: string;
	    writtenPath: string[];
	    status: HeadlessEnvironmentStatus;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessPrepareResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gameDir = source["gameDir"];
	        this.changed = source["changed"];
	        this.message = source["message"];
	        this.writtenPath = source["writtenPath"];
	        this.status = this.convertValues(source["status"], HeadlessEnvironmentStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HeadlessSettings {
	    hostPort: number;
	    serverArchive: string;
	    nebulaConfigPath: string;
	    status: HeadlessEnvironmentStatus;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostPort = source["hostPort"];
	        this.serverArchive = source["serverArchive"];
	        this.nebulaConfigPath = source["nebulaConfigPath"];
	        this.status = this.convertValues(source["status"], HeadlessEnvironmentStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HeadlessStartResult {
	    gameDir: string;
	    started: boolean;
	    skipped: boolean;
	    processId: number;
	    message: string;
	    startCommandText: string;
	    status: HeadlessEnvironmentStatus;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessStartResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gameDir = source["gameDir"];
	        this.started = source["started"];
	        this.skipped = source["skipped"];
	        this.processId = source["processId"];
	        this.message = source["message"];
	        this.startCommandText = source["startCommandText"];
	        this.status = this.convertValues(source["status"], HeadlessEnvironmentStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HeadlessStopResult {
	    gameDir: string;
	    stopped: boolean;
	    skipped: boolean;
	    processId: number;
	    hostPort: number;
	    message: string;
	    status: HeadlessEnvironmentStatus;
	
	    static createFrom(source: any = {}) {
	        return new HeadlessStopResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gameDir = source["gameDir"];
	        this.stopped = source["stopped"];
	        this.skipped = source["skipped"];
	        this.processId = source["processId"];
	        this.hostPort = source["hostPort"];
	        this.message = source["message"];
	        this.status = this.convertValues(source["status"], HeadlessEnvironmentStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InstallConflictDTO {
	    packageKey: string;
	    componentKey: string;
	    componentName: string;
	    componentVersion: string;
	    targetPath: string;
	    relativePath: string;
	    incomingSha256: string;
	    existingSha256: string;
	    existingPackageKey: string;
	    existingPackageName: string;
	    existingComponentKey: string;
	    existingComponentName: string;
	    existingComponentVersion: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new InstallConflictDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packageKey = source["packageKey"];
	        this.componentKey = source["componentKey"];
	        this.componentName = source["componentName"];
	        this.componentVersion = source["componentVersion"];
	        this.targetPath = source["targetPath"];
	        this.relativePath = source["relativePath"];
	        this.incomingSha256 = source["incomingSha256"];
	        this.existingSha256 = source["existingSha256"];
	        this.existingPackageKey = source["existingPackageKey"];
	        this.existingPackageName = source["existingPackageName"];
	        this.existingComponentKey = source["existingComponentKey"];
	        this.existingComponentName = source["existingComponentName"];
	        this.existingComponentVersion = source["existingComponentVersion"];
	        this.message = source["message"];
	    }
	}
	export class InstallProgressSnapshot {
	    packageKey: string;
	    stage: string;
	    status: string;
	    percent: number;
	    current: number;
	    total: number;
	    bytesPerSecond: number;
	    message: string;
	    state: string;
	    errorMessage: string;
	    conflict?: InstallConflictDTO;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new InstallProgressSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packageKey = source["packageKey"];
	        this.stage = source["stage"];
	        this.status = source["status"];
	        this.percent = source["percent"];
	        this.current = source["current"];
	        this.total = source["total"];
	        this.bytesPerSecond = source["bytesPerSecond"];
	        this.message = source["message"];
	        this.state = source["state"];
	        this.errorMessage = source["errorMessage"];
	        this.conflict = this.convertValues(source["conflict"], InstallConflictDTO);
	        this.updatedAt = source["updatedAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InstalledComponentSummary {
	    componentKey: string;
	    namespace: string;
	    name: string;
	    displayName: string;
	    version: string;
	    fileCount: number;
	
	    static createFrom(source: any = {}) {
	        return new InstalledComponentSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.componentKey = source["componentKey"];
	        this.namespace = source["namespace"];
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.version = source["version"];
	        this.fileCount = source["fileCount"];
	    }
	}
	export class InstalledPackageSummary {
	    packageKey: string;
	    source: string;
	    namespace: string;
	    name: string;
	    displayName: string;
	    version: string;
	    author: string;
	    description: string;
	    packageUrl: string;
	    installedAt: string;
	    fileCount: number;
	    sizeBytes: number;
	    pluginDirs: string[];
	    components: InstalledComponentSummary[];
	
	    static createFrom(source: any = {}) {
	        return new InstalledPackageSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packageKey = source["packageKey"];
	        this.source = source["source"];
	        this.namespace = source["namespace"];
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.version = source["version"];
	        this.author = source["author"];
	        this.description = source["description"];
	        this.packageUrl = source["packageUrl"];
	        this.installedAt = source["installedAt"];
	        this.fileCount = source["fileCount"];
	        this.sizeBytes = source["sizeBytes"];
	        this.pluginDirs = source["pluginDirs"];
	        this.components = this.convertValues(source["components"], InstalledComponentSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PackageInstallResult {
	    packageKey: string;
	    packageName: string;
	    gameDir: string;
	    pluginRoot: string;
	    installed: boolean;
	    uninstalled: boolean;
	    skipped: boolean;
	    message: string;
	    dependencies: DependencyInstallResult[];
	    bepInExStatus: BepInExStatus;
	
	    static createFrom(source: any = {}) {
	        return new PackageInstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packageKey = source["packageKey"];
	        this.packageName = source["packageName"];
	        this.gameDir = source["gameDir"];
	        this.pluginRoot = source["pluginRoot"];
	        this.installed = source["installed"];
	        this.uninstalled = source["uninstalled"];
	        this.skipped = source["skipped"];
	        this.message = source["message"];
	        this.dependencies = this.convertValues(source["dependencies"], DependencyInstallResult);
	        this.bepInExStatus = this.convertValues(source["bepInExStatus"], BepInExStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace deeplink {
	
	export class Target {
	    shareCode: string;
	
	    static createFrom(source: any = {}) {
	        return new Target(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.shareCode = source["shareCode"];
	    }
	}

}

export namespace diagnostics {
	
	export class Health {
	    directory: string;
	    sessionId: string;
	    fileError: string;
	    fallback: boolean;
	    memoryCount: number;
	    dropped: number;
	    noiseSuppressed: number;
	
	    static createFrom(source: any = {}) {
	        return new Health(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.directory = source["directory"];
	        this.sessionId = source["sessionId"];
	        this.fileError = source["fileError"];
	        this.fallback = source["fallback"];
	        this.memoryCount = source["memoryCount"];
	        this.dropped = source["dropped"];
	        this.noiseSuppressed = source["noiseSuppressed"];
	    }
	}

}

export namespace environment {
	
	export class BlueprintArea {
	    index: number;
	    parentIndex: number;
	    tropicAnchor: number;
	    areaSegments: number;
	    anchorLocalOffsetX: number;
	    anchorLocalOffsetY: number;
	    width: number;
	    height: number;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintArea(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.parentIndex = source["parentIndex"];
	        this.tropicAnchor = source["tropicAnchor"];
	        this.areaSegments = source["areaSegments"];
	        this.anchorLocalOffsetX = source["anchorLocalOffsetX"];
	        this.anchorLocalOffsetY = source["anchorLocalOffsetY"];
	        this.width = source["width"];
	        this.height = source["height"];
	    }
	}
	export class BlueprintPointFloat {
	    x: number;
	    y: number;
	    z: number;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintPointFloat(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	    }
	}
	export class BlueprintBuilding {
	    num: number;
	    index: number;
	    itemId: number;
	    itemName: string;
	    modelIndex: number;
	    areaIndex: number;
	    localOffset: BlueprintPointFloat;
	    yaw: number;
	    tilt?: number;
	    pitch?: number;
	    localOffset2?: BlueprintPointFloat;
	    yaw2?: number;
	    tilt2?: number;
	    pitch2?: number;
	    outputObjIdx: number;
	    inputObjIdx: number;
	    outputToSlot: number;
	    inputFromSlot: number;
	    outputFromSlot: number;
	    inputToSlot: number;
	    outputOffset: number;
	    inputOffset: number;
	    recipeId: number;
	    filterId: number;
	    parameters: number[];
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintBuilding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.num = source["num"];
	        this.index = source["index"];
	        this.itemId = source["itemId"];
	        this.itemName = source["itemName"];
	        this.modelIndex = source["modelIndex"];
	        this.areaIndex = source["areaIndex"];
	        this.localOffset = this.convertValues(source["localOffset"], BlueprintPointFloat);
	        this.yaw = source["yaw"];
	        this.tilt = source["tilt"];
	        this.pitch = source["pitch"];
	        this.localOffset2 = this.convertValues(source["localOffset2"], BlueprintPointFloat);
	        this.yaw2 = source["yaw2"];
	        this.tilt2 = source["tilt2"];
	        this.pitch2 = source["pitch2"];
	        this.outputObjIdx = source["outputObjIdx"];
	        this.inputObjIdx = source["inputObjIdx"];
	        this.outputToSlot = source["outputToSlot"];
	        this.inputFromSlot = source["inputFromSlot"];
	        this.outputFromSlot = source["outputFromSlot"];
	        this.inputToSlot = source["inputToSlot"];
	        this.outputOffset = source["outputOffset"];
	        this.inputOffset = source["inputOffset"];
	        this.recipeId = source["recipeId"];
	        this.filterId = source["filterId"];
	        this.parameters = source["parameters"];
	        this.content = source["content"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BlueprintPointInt {
	    x: number;
	    y: number;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintPointInt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	    }
	}
	export class BlueprintBinary {
	    version: number;
	    cursorOffset: BlueprintPointInt;
	    cursorTargetArea: number;
	    dragBoxSize: BlueprintPointInt;
	    primaryAreaIdx: number;
	    areas: BlueprintArea[];
	    buildings: BlueprintBuilding[];
	    trailingBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintBinary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.cursorOffset = this.convertValues(source["cursorOffset"], BlueprintPointInt);
	        this.cursorTargetArea = source["cursorTargetArea"];
	        this.dragBoxSize = this.convertValues(source["dragBoxSize"], BlueprintPointInt);
	        this.primaryAreaIdx = source["primaryAreaIdx"];
	        this.areas = this.convertValues(source["areas"], BlueprintArea);
	        this.buildings = this.convertValues(source["buildings"], BlueprintBuilding);
	        this.trailingBytes = source["trailingBytes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class BlueprintItemGroup {
	    itemId: number;
	    itemName: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintItemGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.itemName = source["itemName"];
	        this.count = source["count"];
	    }
	}
	export class BlueprintSummary {
	    areaCount: number;
	    buildingCount: number;
	    connectionCount: number;
	    parameterizedCount: number;
	    contentCount: number;
	    itemGroups: BlueprintItemGroup[];
	
	    static createFrom(source: any = {}) {
	        return new BlueprintSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.areaCount = source["areaCount"];
	        this.buildingCount = source["buildingCount"];
	        this.connectionCount = source["connectionCount"];
	        this.parameterizedCount = source["parameterizedCount"];
	        this.contentCount = source["contentCount"];
	        this.itemGroups = this.convertValues(source["itemGroups"], BlueprintItemGroup);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BlueprintMeta {
	    rawFields: string[];
	    title: string;
	    description: string;
	    gameVersion: string;
	    createdAt: string;
	    checksum: string;
	    icons: string[];
	
	    static createFrom(source: any = {}) {
	        return new BlueprintMeta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rawFields = source["rawFields"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.gameVersion = source["gameVersion"];
	        this.createdAt = source["createdAt"];
	        this.checksum = source["checksum"];
	        this.icons = source["icons"];
	    }
	}
	export class BlueprintDecodeResult {
	    meta: BlueprintMeta;
	    binary: BlueprintBinary;
	    summary: BlueprintSummary;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintDecodeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.meta = this.convertValues(source["meta"], BlueprintMeta);
	        this.binary = this.convertValues(source["binary"], BlueprintBinary);
	        this.summary = this.convertValues(source["summary"], BlueprintSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	
	export class EnvironmentBatchDeleteFailure {
	    itemId: string;
	    name: string;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBatchDeleteFailure(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.reason = source["reason"];
	    }
	}
	export class EnvironmentSaveItem {
	    id: string;
	    name: string;
	    fileName: string;
	    relativePath: string;
	    sizeBytes: number;
	    lastModifiedAt: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentSaveItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.fileName = source["fileName"];
	        this.relativePath = source["relativePath"];
	        this.sizeBytes = source["sizeBytes"];
	        this.lastModifiedAt = source["lastModifiedAt"];
	        this.status = source["status"];
	    }
	}
	export class EnvironmentBlueprintItem {
	    id: string;
	    parentId: string;
	    type: string;
	    name: string;
	    state: string;
	    sizeBytes: number;
	    updatedAt: string;
	    relativePath: string;
	    extension: string;
	    childCount: number;
	    blueprintKind?: string;
	    iconLayout?: number;
	    icons?: number[];
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBlueprintItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.parentId = source["parentId"];
	        this.type = source["type"];
	        this.name = source["name"];
	        this.state = source["state"];
	        this.sizeBytes = source["sizeBytes"];
	        this.updatedAt = source["updatedAt"];
	        this.relativePath = source["relativePath"];
	        this.extension = source["extension"];
	        this.childCount = source["childCount"];
	        this.blueprintKind = source["blueprintKind"];
	        this.iconLayout = source["iconLayout"];
	        this.icons = source["icons"];
	    }
	}
	export class EnvironmentBlueprintBreadcrumb {
	    id: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBlueprintBreadcrumb(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class EnvironmentBlueprintPage {
	    parentId: string;
	    breadcrumbs: EnvironmentBlueprintBreadcrumb[];
	    items: EnvironmentBlueprintItem[];
	    totalBlueprints: number;
	    enabledBlueprints: number;
	    totalFolders: number;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBlueprintPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.parentId = source["parentId"];
	        this.breadcrumbs = this.convertValues(source["breadcrumbs"], EnvironmentBlueprintBreadcrumb);
	        this.items = this.convertValues(source["items"], EnvironmentBlueprintItem);
	        this.totalBlueprints = source["totalBlueprints"];
	        this.enabledBlueprints = source["enabledBlueprints"];
	        this.totalFolders = source["totalFolders"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EnvironmentModItem {
	    id: string;
	    name: string;
	    version: string;
	    author: string;
	    description: string;
	    state: string;
	    sizeBytes: number;
	    updatedAt: string;
	    libraryPath: string;
	    supported: boolean;
	    warning: string;
	    installerManaged: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentModItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.author = source["author"];
	        this.description = source["description"];
	        this.state = source["state"];
	        this.sizeBytes = source["sizeBytes"];
	        this.updatedAt = source["updatedAt"];
	        this.libraryPath = source["libraryPath"];
	        this.supported = source["supported"];
	        this.warning = source["warning"];
	        this.installerManaged = source["installerManaged"];
	    }
	}
	export class EnvironmentBatchDeleteResult {
	    message: string;
	    operationId: number;
	    deletedCount: number;
	    failedCount: number;
	    failedItems: EnvironmentBatchDeleteFailure[];
	    mods?: EnvironmentModItem[];
	    blueprintPage?: EnvironmentBlueprintPage;
	    saves?: EnvironmentSaveItem[];
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBatchDeleteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.message = source["message"];
	        this.operationId = source["operationId"];
	        this.deletedCount = source["deletedCount"];
	        this.failedCount = source["failedCount"];
	        this.failedItems = this.convertValues(source["failedItems"], EnvironmentBatchDeleteFailure);
	        this.mods = this.convertValues(source["mods"], EnvironmentModItem);
	        this.blueprintPage = this.convertValues(source["blueprintPage"], EnvironmentBlueprintPage);
	        this.saves = this.convertValues(source["saves"], EnvironmentSaveItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EnvironmentBlueprintDetail {
	    kind: string;
	    item: EnvironmentBlueprintItem;
	    libraryPath: string;
	    code: string;
	    previewCode?: string;
	    parsed: BlueprintDecodeResult;
	    sphere?: sphereblueprint.Blueprint;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBlueprintDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.item = this.convertValues(source["item"], EnvironmentBlueprintItem);
	        this.libraryPath = source["libraryPath"];
	        this.code = source["code"];
	        this.previewCode = source["previewCode"];
	        this.parsed = this.convertValues(source["parsed"], BlueprintDecodeResult);
	        this.sphere = this.convertValues(source["sphere"], sphereblueprint.Blueprint);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EnvironmentBlueprintMigrationEntry {
	    itemId: string;
	    name: string;
	    oldRelativePath: string;
	    newRelativePath: string;
	    oldTargetPath: string;
	    newTargetPath: string;
	    conflict: boolean;
	    conflictReason: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBlueprintMigrationEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.oldRelativePath = source["oldRelativePath"];
	        this.newRelativePath = source["newRelativePath"];
	        this.oldTargetPath = source["oldTargetPath"];
	        this.newTargetPath = source["newTargetPath"];
	        this.conflict = source["conflict"];
	        this.conflictReason = source["conflictReason"];
	    }
	}
	export class EnvironmentBlueprintMigrationPreview {
	    itemId: string;
	    operation: string;
	    targetParentId: string;
	    targetName: string;
	    requiresConfirmation: boolean;
	    enabledBlueprints: number;
	    conflicts: number;
	    entries: EnvironmentBlueprintMigrationEntry[];
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBlueprintMigrationPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.operation = source["operation"];
	        this.targetParentId = source["targetParentId"];
	        this.targetName = source["targetName"];
	        this.requiresConfirmation = source["requiresConfirmation"];
	        this.enabledBlueprints = source["enabledBlueprints"];
	        this.conflicts = source["conflicts"];
	        this.entries = this.convertValues(source["entries"], EnvironmentBlueprintMigrationEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EnvironmentBlueprintMigrationRequest {
	    itemId: string;
	    operation: string;
	    targetParentId: string;
	    targetName: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentBlueprintMigrationRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.operation = source["operation"];
	        this.targetParentId = source["targetParentId"];
	        this.targetName = source["targetName"];
	    }
	}
	
	export class EnvironmentInitialSyncPreview {
	    kind: string;
	    mods: number;
	    blueprints: number;
	    saves: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentInitialSyncPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.mods = source["mods"];
	        this.blueprints = source["blueprints"];
	        this.saves = source["saves"];
	        this.message = source["message"];
	    }
	}
	export class EnvironmentInitialSyncRequest {
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentInitialSyncRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	    }
	}
	export class EnvironmentLibraryCounts {
	    mods: number;
	    blueprints: number;
	    blueprintFolders: number;
	    saves: number;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentLibraryCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mods = source["mods"];
	        this.blueprints = source["blueprints"];
	        this.blueprintFolders = source["blueprintFolders"];
	        this.saves = source["saves"];
	    }
	}
	export class RootResolution {
	    path: string;
	    source: string;
	    confidence: string;
	    needConfirm: boolean;
	    exists: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new RootResolution(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.source = source["source"];
	        this.confidence = source["confidence"];
	        this.needConfirm = source["needConfirm"];
	        this.exists = source["exists"];
	        this.message = source["message"];
	    }
	}
	export class EnvironmentOverview {
	    appDataRoot: string;
	    modRoot: RootResolution;
	    blueprintRoot: RootResolution;
	    saveRoot: RootResolution;
	    libraryCounts: EnvironmentLibraryCounts;
	    initialSync: EnvironmentInitialSyncPreview;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentOverview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.appDataRoot = source["appDataRoot"];
	        this.modRoot = this.convertValues(source["modRoot"], RootResolution);
	        this.blueprintRoot = this.convertValues(source["blueprintRoot"], RootResolution);
	        this.saveRoot = this.convertValues(source["saveRoot"], RootResolution);
	        this.libraryCounts = this.convertValues(source["libraryCounts"], EnvironmentLibraryCounts);
	        this.initialSync = this.convertValues(source["initialSync"], EnvironmentInitialSyncPreview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EnvironmentInitialSyncResult {
	    kind: string;
	    syncedMods: number;
	    syncedBlueprints: number;
	    indexedSaves: number;
	    failures: string[];
	    overview: EnvironmentOverview;
	    operationId: number;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentInitialSyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.syncedMods = source["syncedMods"];
	        this.syncedBlueprints = source["syncedBlueprints"];
	        this.indexedSaves = source["indexedSaves"];
	        this.failures = source["failures"];
	        this.overview = this.convertValues(source["overview"], EnvironmentOverview);
	        this.operationId = source["operationId"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EnvironmentManagedStateIssue {
	    itemId: string;
	    kind: string;
	    state: string;
	    reason: string;
	    message: string;
	    relativePath: string;
	    targetPath: string;
	    expectedRoot: string;
	    recordedRoot: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentManagedStateIssue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.kind = source["kind"];
	        this.state = source["state"];
	        this.reason = source["reason"];
	        this.message = source["message"];
	        this.relativePath = source["relativePath"];
	        this.targetPath = source["targetPath"];
	        this.expectedRoot = source["expectedRoot"];
	        this.recordedRoot = source["recordedRoot"];
	    }
	}
	export class EnvironmentManagedStateSummary {
	    kind: string;
	    checkedRecords: number;
	    checkedItems: number;
	    changedItems: number;
	    conflictItems: number;
	    missingItems: number;
	    issues: EnvironmentManagedStateIssue[];
	    operationId: number;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentManagedStateSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.checkedRecords = source["checkedRecords"];
	        this.checkedItems = source["checkedItems"];
	        this.changedItems = source["changedItems"];
	        this.conflictItems = source["conflictItems"];
	        this.missingItems = source["missingItems"];
	        this.issues = this.convertValues(source["issues"], EnvironmentManagedStateIssue);
	        this.operationId = source["operationId"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EnvironmentModDependency {
	    name: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentModDependency(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	    }
	}
	export class EnvironmentModDetail {
	    id: string;
	    name: string;
	    version: string;
	    author: string;
	    description: string;
	    websiteUrl: string;
	    dependencies: EnvironmentModDependency[];
	    libraryPath: string;
	    supported: boolean;
	    warning: string;
	    rawManifest: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentModDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.author = source["author"];
	        this.description = source["description"];
	        this.websiteUrl = source["websiteUrl"];
	        this.dependencies = this.convertValues(source["dependencies"], EnvironmentModDependency);
	        this.libraryPath = source["libraryPath"];
	        this.supported = source["supported"];
	        this.warning = source["warning"];
	        this.rawManifest = source["rawManifest"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EnvironmentOperation {
	    id: number;
	    operation: string;
	    kind: string;
	    itemId: string;
	    status: string;
	    message: string;
	    detail: number[];
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentOperation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.operation = source["operation"];
	        this.kind = source["kind"];
	        this.itemId = source["itemId"];
	        this.status = source["status"];
	        this.message = source["message"];
	        this.detail = source["detail"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class EnvironmentOperationResult {
	    message: string;
	    operationId: number;
	    mod?: EnvironmentModItem;
	    mods?: EnvironmentModItem[];
	    blueprint?: EnvironmentBlueprintItem;
	    blueprintPage?: EnvironmentBlueprintPage;
	    saves?: EnvironmentSaveItem[];
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentOperationResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.message = source["message"];
	        this.operationId = source["operationId"];
	        this.mod = this.convertValues(source["mod"], EnvironmentModItem);
	        this.mods = this.convertValues(source["mods"], EnvironmentModItem);
	        this.blueprint = this.convertValues(source["blueprint"], EnvironmentBlueprintItem);
	        this.blueprintPage = this.convertValues(source["blueprintPage"], EnvironmentBlueprintPage);
	        this.saves = this.convertValues(source["saves"], EnvironmentSaveItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class EnvironmentPathSelection {
	    paths: string[];
	    canceled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentPathSelection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.paths = source["paths"];
	        this.canceled = source["canceled"];
	    }
	}
	export class EnvironmentRecoverySummary {
	    pendingOperations: number;
	    recoveredOperations: number;
	    failedOperations: number;
	    removedPaths: string[];
	    failedPaths: string[];
	    managedState?: EnvironmentManagedStateSummary;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentRecoverySummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pendingOperations = source["pendingOperations"];
	        this.recoveredOperations = source["recoveredOperations"];
	        this.failedOperations = source["failedOperations"];
	        this.removedPaths = source["removedPaths"];
	        this.failedPaths = source["failedPaths"];
	        this.managedState = this.convertValues(source["managedState"], EnvironmentManagedStateSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EnvironmentRootDirectoryResult {
	    kind: string;
	    root: RootResolution;
	    overview: EnvironmentOverview;
	
	    static createFrom(source: any = {}) {
	        return new EnvironmentRootDirectoryResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.root = this.convertValues(source["root"], RootResolution);
	        this.overview = this.convertValues(source["overview"], EnvironmentOverview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace exact {
	
	export class Rational {
	    numerator: string;
	    denominator: string;
	    decimal: string;
	
	    static createFrom(source: any = {}) {
	        return new Rational(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.numerator = source["numerator"];
	        this.denominator = source["denominator"];
	        this.decimal = source["decimal"];
	    }
	}

}

export namespace factorycontract {
	
	export class ChunkRequest {
	    token: string;
	    offset: number;
	
	    static createFrom(source: any = {}) {
	        return new ChunkRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.offset = source["offset"];
	    }
	}
	export class ChunkResult {
	    text: string;
	    nextOffset: number;
	    done: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ChunkResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.nextOffset = source["nextOffset"];
	        this.done = source["done"];
	    }
	}
	export class ChunkResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: ChunkResult;
	
	    static createFrom(source: any = {}) {
	        return new ChunkResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], ChunkResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class DatasetDetail {
	    densityLatitudeOptions: build.DensityLatitudeOption[];
	    densityProfileVersion: string;
	    info: quant.DatasetInfo;
	    items: quant.Item[];
	    recipes: quant.Recipe[];
	
	    static createFrom(source: any = {}) {
	        return new DatasetDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.densityLatitudeOptions = this.convertValues(source["densityLatitudeOptions"], build.DensityLatitudeOption);
	        this.densityProfileVersion = source["densityProfileVersion"];
	        this.info = this.convertValues(source["info"], quant.DatasetInfo);
	        this.items = this.convertValues(source["items"], quant.Item);
	        this.recipes = this.convertValues(source["recipes"], quant.Recipe);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DatasetDetailResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: DatasetDetail;
	
	    static createFrom(source: any = {}) {
	        return new DatasetDetailResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], DatasetDetail);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DatasetResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data: quant.DatasetInfo[];
	
	    static createFrom(source: any = {}) {
	        return new DatasetResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], quant.DatasetInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DecodeRequest {
	    blueprint: string;
	    strict?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DecodeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.blueprint = source["blueprint"];
	        this.strict = source["strict"];
	    }
	}
	export class DecodeResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: blueprint.Document;
	
	    static createFrom(source: any = {}) {
	        return new DecodeResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], blueprint.Document);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EncodeRequest {
	    document: blueprint.Document;
	    envelope?: number;
	    recompute: boolean;
	
	    static createFrom(source: any = {}) {
	        return new EncodeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.document = this.convertValues(source["document"], blueprint.Document);
	        this.envelope = source["envelope"];
	        this.recompute = source["recompute"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EncodeResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: blueprint.EncodeResult;
	
	    static createFrom(source: any = {}) {
	        return new EncodeResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], blueprint.EncodeResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class GenerateResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: build.Result;
	
	    static createFrom(source: any = {}) {
	        return new GenerateResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], build.Result);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InspectRequest {
	    blueprint: string;
	    dataset: string;
	
	    static createFrom(source: any = {}) {
	        return new InspectRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.blueprint = source["blueprint"];
	        this.dataset = source["dataset"];
	    }
	}
	export class InspectedMachine {
	    buildingIndex: number;
	    recipeId: number;
	    machineId: number;
	    outputs: quant.ItemRate[];
	
	    static createFrom(source: any = {}) {
	        return new InspectedMachine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.buildingIndex = source["buildingIndex"];
	        this.recipeId = source["recipeId"];
	        this.machineId = source["machineId"];
	        this.outputs = this.convertValues(source["outputs"], quant.ItemRate);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Inspection {
	    summary: blueprint.Summary;
	    machines: InspectedMachine[];
	    outputs: quant.ItemRate[];
	    netRates: quant.ItemRate[];
	    unknownIds: number[];
	    warnings: string[];
	
	    static createFrom(source: any = {}) {
	        return new Inspection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.summary = this.convertValues(source["summary"], blueprint.Summary);
	        this.machines = this.convertValues(source["machines"], InspectedMachine);
	        this.outputs = this.convertValues(source["outputs"], quant.ItemRate);
	        this.netRates = this.convertValues(source["netRates"], quant.ItemRate);
	        this.unknownIds = source["unknownIds"];
	        this.warnings = source["warnings"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InspectResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: Inspection;
	
	    static createFrom(source: any = {}) {
	        return new InspectResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], Inspection);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class QuantResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: quant.Result;
	
	    static createFrom(source: any = {}) {
	        return new QuantResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], quant.Result);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReportStitchSession {
	    sessionId: string;
	    tileWidth: number;
	    bandHeight: number;
	
	    static createFrom(source: any = {}) {
	        return new ReportStitchSession(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.tileWidth = source["tileWidth"];
	        this.bandHeight = source["bandHeight"];
	    }
	}
	export class WorkspaceCodeDecodeRequest {
	    code: string;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceCodeDecodeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	    }
	}
	export class WorkspaceCodeDecodeResult {
	    name: string;
	    request: quant.Request;
	    plan: quant.Result;
	    setting: build.Setting;
	    surfaceLayout?: build.SurfaceLayout;
	    mode: number;
	    density: string;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceCodeDecodeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.request = this.convertValues(source["request"], quant.Request);
	        this.plan = this.convertValues(source["plan"], quant.Result);
	        this.setting = this.convertValues(source["setting"], build.Setting);
	        this.surfaceLayout = this.convertValues(source["surfaceLayout"], build.SurfaceLayout);
	        this.mode = source["mode"];
	        this.density = source["density"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class WorkspaceCodeDecodeResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: WorkspaceCodeDecodeResult;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceCodeDecodeResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], WorkspaceCodeDecodeResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class WorkspaceCodeEncodeRequest {
	    name?: string;
	    request: quant.Request;
	    setting: build.Setting;
	    surfaceLayout?: build.SurfaceLayout;
	    mode: number;
	    density: string;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceCodeEncodeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.request = this.convertValues(source["request"], quant.Request);
	        this.setting = this.convertValues(source["setting"], build.Setting);
	        this.surfaceLayout = this.convertValues(source["surfaceLayout"], build.SurfaceLayout);
	        this.mode = source["mode"];
	        this.density = source["density"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class WorkspaceCodeEncodeResult {
	    code: string;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceCodeEncodeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	    }
	}
	export class WorkspaceCodeEncodeResponse {
	    code: string;
	    message: string;
	    suggestion?: string;
	    detail?: string;
	    data?: WorkspaceCodeEncodeResult;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceCodeEncodeResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.suggestion = source["suggestion"];
	        this.detail = source["detail"];
	        this.data = this.convertValues(source["data"], WorkspaceCodeEncodeResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class WorkspaceRequest {
	    density: string;
	    densityProfileVersion: string;
	    name: string;
	    request: quant.Request;
	    plan: quant.Result;
	    setting: build.Setting;
	    surfaceLayout?: build.SurfaceLayout;
	    mode: number;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.density = source["density"];
	        this.densityProfileVersion = source["densityProfileVersion"];
	        this.name = source["name"];
	        this.request = this.convertValues(source["request"], quant.Request);
	        this.plan = this.convertValues(source["plan"], quant.Result);
	        this.setting = this.convertValues(source["setting"], build.Setting);
	        this.surfaceLayout = this.convertValues(source["surfaceLayout"], build.SurfaceLayout);
	        this.mode = source["mode"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace feedback {
	
	export class Bounds {
	    minX: number;
	    minY: number;
	    maxX: number;
	    maxY: number;
	
	    static createFrom(source: any = {}) {
	        return new Bounds(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.minX = source["minX"];
	        this.minY = source["minY"];
	        this.maxX = source["maxX"];
	        this.maxY = source["maxY"];
	    }
	}
	export class DetailRequest {
	    sessionKey?: string;
	    starId: string;
	    page?: number;
	    pageSize?: number;
	
	    static createFrom(source: any = {}) {
	        return new DetailRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.starId = source["starId"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	}
	export class EditRequest {
	    sessionKey?: string;
	    requestId: string;
	    starId: string;
	    bodyVersion: string;
	    body: string;
	
	    static createFrom(source: any = {}) {
	        return new EditRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.requestId = source["requestId"];
	        this.starId = source["starId"];
	        this.bodyVersion = source["bodyVersion"];
	        this.body = source["body"];
	    }
	}
	export class Entry {
	    id: string;
	    kind: string;
	    body: string;
	    displayName: string;
	    createdAt: string;
	    reviewState: string;
	    bodyVersion: string;
	    reviewVersion: string;
	    reviewReason?: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.body = source["body"];
	        this.displayName = source["displayName"];
	        this.createdAt = source["createdAt"];
	        this.reviewState = source["reviewState"];
	        this.bodyVersion = source["bodyVersion"];
	        this.reviewVersion = source["reviewVersion"];
	        this.reviewReason = source["reviewReason"];
	    }
	}
	export class EntryPage {
	    page: number;
	    pageSize: number;
	    total: number;
	    list: Entry[];
	
	    static createFrom(source: any = {}) {
	        return new EntryPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], Entry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LikeRequest {
	    sessionKey?: string;
	    starId: string;
	    bodyVersion: string;
	    liked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LikeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.starId = source["starId"];
	        this.bodyVersion = source["bodyVersion"];
	        this.liked = source["liked"];
	    }
	}
	export class LikeResult {
	    liked: boolean;
	    likeCount: number;
	
	    static createFrom(source: any = {}) {
	        return new LikeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.liked = source["liked"];
	        this.likeCount = source["likeCount"];
	    }
	}
	export class MapRequest {
	    sessionKey?: string;
	    minX?: number;
	    minY?: number;
	    maxX?: number;
	    maxY?: number;
	    version?: string;
	
	    static createFrom(source: any = {}) {
	        return new MapRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.minX = source["minX"];
	        this.minY = source["minY"];
	        this.maxX = source["maxX"];
	        this.maxY = source["maxY"];
	        this.version = source["version"];
	    }
	}
	export class StarPoint {
	    starId: string;
	    previewVersion?: string;
	    x: number;
	    y: number;
	    z: number;
	    progress: string;
	    brightness: number;
	    count?: number;
	
	    static createFrom(source: any = {}) {
	        return new StarPoint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.starId = source["starId"];
	        this.previewVersion = source["previewVersion"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	        this.progress = source["progress"];
	        this.brightness = source["brightness"];
	        this.count = source["count"];
	    }
	}
	export class MapResult {
	    version: string;
	    bounds: Bounds;
	    unchanged: boolean;
	    points: StarPoint[];
	
	    static createFrom(source: any = {}) {
	        return new MapResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.bounds = this.convertValues(source["bounds"], Bounds);
	        this.unchanged = source["unchanged"];
	        this.points = this.convertValues(source["points"], StarPoint);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MyStar {
	    starId: string;
	    x: number;
	    y: number;
	    z: number;
	    preview: string;
	    displayName?: string;
	    reviewState: string;
	    bodyVersion: string;
	    reviewReason: string;
	    progress: string;
	    withdrawn: boolean;
	    newComment: boolean;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new MyStar(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.starId = source["starId"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	        this.preview = source["preview"];
	        this.displayName = source["displayName"];
	        this.reviewState = source["reviewState"];
	        this.bodyVersion = source["bodyVersion"];
	        this.reviewReason = source["reviewReason"];
	        this.progress = source["progress"];
	        this.withdrawn = source["withdrawn"];
	        this.newComment = source["newComment"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class MineResult {
	    page: number;
	    pageSize: number;
	    total: number;
	    list: MyStar[];
	
	    static createFrom(source: any = {}) {
	        return new MineResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], MyStar);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Notice {
	    id: string;
	    kind: string;
	    starId: string;
	    contentId: string;
	    createdAt: string;
	    readAt?: string | null;
	
	    static createFrom(source: any = {}) {
	        return new Notice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.starId = source["starId"];
	        this.contentId = source["contentId"];
	        this.createdAt = source["createdAt"];
	        this.readAt = source["readAt"];
	    }
	}
	export class NoticesResult {
	    page: number;
	    pageSize: number;
	    total: number;
	    list: Notice[];
	    unreadCount: number;
	
	    static createFrom(source: any = {}) {
	        return new NoticesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], Notice);
	        this.unreadCount = source["unreadCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OKResult {
	    ok: boolean;
	
	    static createFrom(source: any = {}) {
	        return new OKResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	    }
	}
	export class PageRequest {
	    sessionKey?: string;
	    page?: number;
	    pageSize?: number;
	
	    static createFrom(source: any = {}) {
	        return new PageRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	}
	export class PreviewRequest {
	    sessionKey?: string;
	    starId: string;
	
	    static createFrom(source: any = {}) {
	        return new PreviewRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.starId = source["starId"];
	    }
	}
	export class PreviewResult {
	    starId: string;
	    preview: string;
	    displayName?: string;
	
	    static createFrom(source: any = {}) {
	        return new PreviewResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.starId = source["starId"];
	        this.preview = source["preview"];
	        this.displayName = source["displayName"];
	    }
	}
	export class PreviewsRequest {
	    starIds: string[];
	    sessionKey?: string;
	
	    static createFrom(source: any = {}) {
	        return new PreviewsRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.starIds = source["starIds"];
	        this.sessionKey = source["sessionKey"];
	    }
	}
	export class PreviewsResult {
	    items: PreviewResult[];
	
	    static createFrom(source: any = {}) {
	        return new PreviewsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], PreviewResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PublishRequest {
	    sessionKey?: string;
	    requestId: string;
	    body: string;
	    showName: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PublishRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.requestId = source["requestId"];
	        this.body = source["body"];
	        this.showName = source["showName"];
	    }
	}
	export class ReadNoticeRequest {
	    sessionKey?: string;
	    id: string;
	
	    static createFrom(source: any = {}) {
	        return new ReadNoticeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.id = source["id"];
	    }
	}
	export class ReplyRequest {
	    sessionKey?: string;
	    requestId: string;
	    starId: string;
	    bodyVersion: string;
	    kind: string;
	    body: string;
	
	    static createFrom(source: any = {}) {
	        return new ReplyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.requestId = source["requestId"];
	        this.starId = source["starId"];
	        this.bodyVersion = source["bodyVersion"];
	        this.kind = source["kind"];
	        this.body = source["body"];
	    }
	}
	export class ReplyResult {
	    id: string;
	    reviewState: string;
	    bodyVersion: string;
	
	    static createFrom(source: any = {}) {
	        return new ReplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.reviewState = source["reviewState"];
	        this.bodyVersion = source["bodyVersion"];
	    }
	}
	export class SeenRequest {
	    sessionKey?: string;
	    starId: string;
	    reviewVersion: string;
	
	    static createFrom(source: any = {}) {
	        return new SeenRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.starId = source["starId"];
	        this.reviewVersion = source["reviewVersion"];
	    }
	}
	export class StarDetail {
	    starId: string;
	    x: number;
	    y: number;
	    z: number;
	    original: Entry;
	    progress: string;
	    releaseVersion: string;
	    likeCount: number;
	    liked: boolean;
	    owned: boolean;
	    canEdit: boolean;
	    withdrawn: boolean;
	    reviewReason: string;
	    replies: EntryPage;
	    officialReplies: Entry[];
	    supplements: Entry[];
	
	    static createFrom(source: any = {}) {
	        return new StarDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.starId = source["starId"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	        this.original = this.convertValues(source["original"], Entry);
	        this.progress = source["progress"];
	        this.releaseVersion = source["releaseVersion"];
	        this.likeCount = source["likeCount"];
	        this.liked = source["liked"];
	        this.owned = source["owned"];
	        this.canEdit = source["canEdit"];
	        this.withdrawn = source["withdrawn"];
	        this.reviewReason = source["reviewReason"];
	        this.replies = this.convertValues(source["replies"], EntryPage);
	        this.officialReplies = this.convertValues(source["officialReplies"], Entry);
	        this.supplements = this.convertValues(source["supplements"], Entry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class WithdrawRequest {
	    sessionKey?: string;
	    starId: string;
	
	    static createFrom(source: any = {}) {
	        return new WithdrawRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.starId = source["starId"];
	    }
	}
	export class WithdrawResult {
	    starId: string;
	    withdrawn: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WithdrawResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.starId = source["starId"];
	        this.withdrawn = source["withdrawn"];
	    }
	}
	export class WriteStarResult {
	    starId: string;
	    x: number;
	    y: number;
	    z: number;
	    reviewState: string;
	    bodyVersion: string;
	    withdrawn: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WriteStarResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.starId = source["starId"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	        this.reviewState = source["reviewState"];
	        this.bodyVersion = source["bodyVersion"];
	        this.withdrawn = source["withdrawn"];
	    }
	}

}

export namespace forum {
	
	export class AuthorBannerResult {
	    banner: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthorBannerResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.banner = source["banner"];
	    }
	}
	export class Category {
	    id: number;
	    code: string;
	    name: string;
	    sort: number;
	    enabled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Category(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.code = source["code"];
	        this.name = source["name"];
	        this.sort = source["sort"];
	        this.enabled = source["enabled"];
	    }
	}
	export class PostSummary {
	    coverResourceId?: number;
	    id: number;
	    category: Category;
	    title: string;
	    isFeatured: boolean;
	    featuredAt?: string;
	    authorId: number;
	    authorName: string;
	    authorAvatar?: string;
	    authorTitle?: community.TitleBadge;
	    excerpt?: string;
	    createdAt: string;
	    replyCount: number;
	    resourceTypes: string[];
	
	    static createFrom(source: any = {}) {
	        return new PostSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.coverResourceId = source["coverResourceId"];
	        this.id = source["id"];
	        this.category = this.convertValues(source["category"], Category);
	        this.title = source["title"];
	        this.isFeatured = source["isFeatured"];
	        this.featuredAt = source["featuredAt"];
	        this.authorId = source["authorId"];
	        this.authorName = source["authorName"];
	        this.authorAvatar = source["authorAvatar"];
	        this.authorTitle = this.convertValues(source["authorTitle"], community.TitleBadge);
	        this.excerpt = source["excerpt"];
	        this.createdAt = source["createdAt"];
	        this.replyCount = source["replyCount"];
	        this.resourceTypes = source["resourceTypes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AuthorCoCreator {
	    active: boolean;
	    directions: string[];
	    grantedAt: string;
	    profile?: cocreator.CoCreatorProfileDTO;
	    pinnedPosts: PostSummary[];
	
	    static createFrom(source: any = {}) {
	        return new AuthorCoCreator(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.active = source["active"];
	        this.directions = source["directions"];
	        this.grantedAt = source["grantedAt"];
	        this.profile = this.convertValues(source["profile"], cocreator.CoCreatorProfileDTO);
	        this.pinnedPosts = this.convertValues(source["pinnedPosts"], PostSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AuthorLevelSummary {
	    level: number;
	    exp: number;
	    currentLevelExp: number;
	    nextLevelExp: number;
	    titleCode: string;
	    titleName: string;
	    isMax: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AuthorLevelSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.exp = source["exp"];
	        this.currentLevelExp = source["currentLevelExp"];
	        this.nextLevelExp = source["nextLevelExp"];
	        this.titleCode = source["titleCode"];
	        this.titleName = source["titleName"];
	        this.isMax = source["isMax"];
	    }
	}
	export class AuthorTitleItem {
	    code: string;
	    name: string;
	    category: string;
	    style: string;
	    icon?: string;
	    description: string;
	    grantedAt: string;
	    coverImage?: string;
	    ornamentImage?: string;
	    ornamentPosition?: string;
	
	    static createFrom(source: any = {}) {
	        return new AuthorTitleItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.style = source["style"];
	        this.icon = source["icon"];
	        this.description = source["description"];
	        this.grantedAt = source["grantedAt"];
	        this.coverImage = source["coverImage"];
	        this.ornamentImage = source["ornamentImage"];
	        this.ornamentPosition = source["ornamentPosition"];
	    }
	}
	export class AuthorStats {
	    postCount: number;
	    replyCount: number;
	    resourceCount: number;
	
	    static createFrom(source: any = {}) {
	        return new AuthorStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.postCount = source["postCount"];
	        this.replyCount = source["replyCount"];
	        this.resourceCount = source["resourceCount"];
	    }
	}
	export class AuthorProfile {
	    authorId: number;
	    nickName: string;
	    avatar: string;
	    banner: string;
	    joinedAt: string;
	    stats: AuthorStats;
	    equippedTitle?: community.TitleBadge;
	    level?: AuthorLevelSummary;
	    titles?: AuthorTitleItem[];
	    coCreator?: AuthorCoCreator;
	    governanceTarget?: community.AuthorGovernanceTarget;
	
	    static createFrom(source: any = {}) {
	        return new AuthorProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authorId = source["authorId"];
	        this.nickName = source["nickName"];
	        this.avatar = source["avatar"];
	        this.banner = source["banner"];
	        this.joinedAt = source["joinedAt"];
	        this.stats = this.convertValues(source["stats"], AuthorStats);
	        this.equippedTitle = this.convertValues(source["equippedTitle"], community.TitleBadge);
	        this.level = this.convertValues(source["level"], AuthorLevelSummary);
	        this.titles = this.convertValues(source["titles"], AuthorTitleItem);
	        this.coCreator = this.convertValues(source["coCreator"], AuthorCoCreator);
	        this.governanceTarget = this.convertValues(source["governanceTarget"], community.AuthorGovernanceTarget);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AuthorProfileRequest {
	    sessionKey: string;
	    authorId: number;
	    force?: boolean;
	    snapshotOnly?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AuthorProfileRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.authorId = source["authorId"];
	        this.force = source["force"];
	        this.snapshotOnly = source["snapshotOnly"];
	    }
	}
	
	
	export class BlueprintCodeResult {
	    name: string;
	    blueprintCode: string;
	
	    static createFrom(source: any = {}) {
	        return new BlueprintCodeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.blueprintCode = source["blueprintCode"];
	    }
	}
	export class BodyBlock {
	    type: string;
	    text?: string;
	    resourceId?: number;
	    state?: string;
	
	    static createFrom(source: any = {}) {
	        return new BodyBlock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.text = source["text"];
	        this.resourceId = source["resourceId"];
	        this.state = source["state"];
	    }
	}
	
	export class DeletePostRequest {
	    sessionKey: string;
	    postId: number;
	
	    static createFrom(source: any = {}) {
	        return new DeletePostRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.postId = source["postId"];
	    }
	}
	export class DeleteReplyRequest {
	    sessionKey: string;
	    postId: number;
	    replyId: number;
	
	    static createFrom(source: any = {}) {
	        return new DeleteReplyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.postId = source["postId"];
	        this.replyId = source["replyId"];
	    }
	}
	export class DeleteReplyResult {
	    id: number;
	    postId: number;
	    rootReplyId: number;
	
	    static createFrom(source: any = {}) {
	        return new DeleteReplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.postId = source["postId"];
	        this.rootReplyId = source["rootReplyId"];
	    }
	}
	export class DroppedImageFileInput {
	    name: string;
	    contentBase64: string;
	
	    static createFrom(source: any = {}) {
	        return new DroppedImageFileInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.contentBase64 = source["contentBase64"];
	    }
	}
	export class EquipMyTitleRequest {
	    sessionKey: string;
	    titleCode: string;
	
	    static createFrom(source: any = {}) {
	        return new EquipMyTitleRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.titleCode = source["titleCode"];
	    }
	}
	export class ExpRuleItem {
	    key: string;
	    label: string;
	    exp: number;
	    note: string;
	
	    static createFrom(source: any = {}) {
	        return new ExpRuleItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.exp = source["exp"];
	        this.note = source["note"];
	    }
	}
	export class FileLimits {
	    maxImageBytes: number;
	    maxVideoBytes: number;
	    maxBlueprintBytes: number;
	    maxModBytes: number;
	    maxSaveBytes: number;
	    maxCoverBytes: number;
	    maxAuthorBannerBytes: number;
	    quotaBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new FileLimits(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.maxImageBytes = source["maxImageBytes"];
	        this.maxVideoBytes = source["maxVideoBytes"];
	        this.maxBlueprintBytes = source["maxBlueprintBytes"];
	        this.maxModBytes = source["maxModBytes"];
	        this.maxSaveBytes = source["maxSaveBytes"];
	        this.maxCoverBytes = source["maxCoverBytes"];
	        this.maxAuthorBannerBytes = source["maxAuthorBannerBytes"];
	        this.quotaBytes = source["quotaBytes"];
	    }
	}
	export class ReplyLimits {
	    bodyMaxChars: number;
	    maxImages: number;
	    maxEmojis: number;
	    maxMentions: number;
	
	    static createFrom(source: any = {}) {
	        return new ReplyLimits(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bodyMaxChars = source["bodyMaxChars"];
	        this.maxImages = source["maxImages"];
	        this.maxEmojis = source["maxEmojis"];
	        this.maxMentions = source["maxMentions"];
	    }
	}
	export class PostLimits {
	    titleMaxChars: number;
	    bodyMaxChars: number;
	    maxImages: number;
	    maxEmojis: number;
	    maxMentions: number;
	    maxStyles: number;
	
	    static createFrom(source: any = {}) {
	        return new PostLimits(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.titleMaxChars = source["titleMaxChars"];
	        this.bodyMaxChars = source["bodyMaxChars"];
	        this.maxImages = source["maxImages"];
	        this.maxEmojis = source["maxEmojis"];
	        this.maxMentions = source["maxMentions"];
	        this.maxStyles = source["maxStyles"];
	    }
	}
	export class ForumLimits {
	    post: PostLimits;
	    reply: ReplyLimits;
	    files: FileLimits;
	    coCreatorPrivileges?: string[];
	    governanceCapabilities?: community.GovernanceCapabilities;
	    muteStatus?: community.MuteStatus;
	
	    static createFrom(source: any = {}) {
	        return new ForumLimits(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.post = this.convertValues(source["post"], PostLimits);
	        this.reply = this.convertValues(source["reply"], ReplyLimits);
	        this.files = this.convertValues(source["files"], FileLimits);
	        this.coCreatorPrivileges = source["coCreatorPrivileges"];
	        this.governanceCapabilities = this.convertValues(source["governanceCapabilities"], community.GovernanceCapabilities);
	        this.muteStatus = this.convertValues(source["muteStatus"], community.MuteStatus);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class IDResult {
	    id: number;
	
	    static createFrom(source: any = {}) {
	        return new IDResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	    }
	}
	export class LocalDraftDetail {
	    id: number;
	    categoryId: number;
	    title: string;
	    body: string;
	    coverJpeg?: string;
	    bindingsJson: string;
	    missingFiles: string[];
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new LocalDraftDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.categoryId = source["categoryId"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.coverJpeg = source["coverJpeg"];
	        this.bindingsJson = source["bindingsJson"];
	        this.missingFiles = source["missingFiles"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class LocalDraftIDRequest {
	    sessionKey: string;
	    id: number;
	
	    static createFrom(source: any = {}) {
	        return new LocalDraftIDRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.id = source["id"];
	    }
	}
	export class LocalDraftSummary {
	    id: number;
	    categoryId: number;
	    title: string;
	    excerpt: string;
	    hasCover: boolean;
	    resourceSummary: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new LocalDraftSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.categoryId = source["categoryId"];
	        this.title = source["title"];
	        this.excerpt = source["excerpt"];
	        this.hasCover = source["hasCover"];
	        this.resourceSummary = source["resourceSummary"];
	        this.updatedAt = source["updatedAt"];
	    }
	}
	export class SelectedLocalFile {
	    path: string;
	    name: string;
	    size: number;
	    ext: string;
	    contentType: string;
	    previewUrl?: string;
	    previewToken?: string;
	
	    static createFrom(source: any = {}) {
	        return new SelectedLocalFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.ext = source["ext"];
	        this.contentType = source["contentType"];
	        this.previewUrl = source["previewUrl"];
	        this.previewToken = source["previewToken"];
	    }
	}
	export class MediaSelectionResult {
	    files: SelectedLocalFile[];
	    canceled: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MediaSelectionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = this.convertValues(source["files"], SelectedLocalFile);
	        this.canceled = source["canceled"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MentionUser {
	    userId: number;
	    nickName: string;
	    avatar?: string;
	    equippedTitle?: community.TitleBadge;
	
	    static createFrom(source: any = {}) {
	        return new MentionUser(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.userId = source["userId"];
	        this.nickName = source["nickName"];
	        this.avatar = source["avatar"];
	        this.equippedTitle = this.convertValues(source["equippedTitle"], community.TitleBadge);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MentionUserCandidate {
	    userId: number;
	    nickName: string;
	    avatar?: string;
	    equippedTitle?: community.TitleBadge;
	    isPostAuthor: boolean;
	    isParticipant: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MentionUserCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.userId = source["userId"];
	        this.nickName = source["nickName"];
	        this.avatar = source["avatar"];
	        this.equippedTitle = this.convertValues(source["equippedTitle"], community.TitleBadge);
	        this.isPostAuthor = source["isPostAuthor"];
	        this.isParticipant = source["isParticipant"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MentionUserSearchPage {
	    page: number;
	    pageSize: number;
	    total: number;
	    hasMore: boolean;
	    list: MentionUserCandidate[];
	
	    static createFrom(source: any = {}) {
	        return new MentionUserSearchPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.hasMore = source["hasMore"];
	        this.list = this.convertValues(source["list"], MentionUserCandidate);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MentionUserSearchRequest {
	    sessionKey: string;
	    keyword: string;
	    postId?: number;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new MentionUserSearchRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.keyword = source["keyword"];
	        this.postId = source["postId"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	}
	export class MyPostCounts {
	    all: number;
	    published: number;
	    pending: number;
	    rejected: number;
	    hidden: number;
	
	    static createFrom(source: any = {}) {
	        return new MyPostCounts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.all = source["all"];
	        this.published = source["published"];
	        this.pending = source["pending"];
	        this.rejected = source["rejected"];
	        this.hidden = source["hidden"];
	    }
	}
	export class MyQuota {
	    usedBytes: number;
	    limitBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new MyQuota(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.usedBytes = source["usedBytes"];
	        this.limitBytes = source["limitBytes"];
	    }
	}
	export class MyOverview {
	    quota: MyQuota;
	    postCounts: MyPostCounts;
	
	    static createFrom(source: any = {}) {
	        return new MyOverview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.quota = this.convertValues(source["quota"], MyQuota);
	        this.postCounts = this.convertValues(source["postCounts"], MyPostCounts);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Resource {
	    id: number;
	    type: string;
	    source: string;
	    name: string;
	    blueprintCode?: string;
	    size?: number;
	    sha256?: string;
	    namespace?: string;
	    packageName?: string;
	    version?: string;
	    url?: string;
	    contentType?: string;
	
	    static createFrom(source: any = {}) {
	        return new Resource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.type = source["type"];
	        this.source = source["source"];
	        this.name = source["name"];
	        this.blueprintCode = source["blueprintCode"];
	        this.size = source["size"];
	        this.sha256 = source["sha256"];
	        this.namespace = source["namespace"];
	        this.packageName = source["packageName"];
	        this.version = source["version"];
	        this.url = source["url"];
	        this.contentType = source["contentType"];
	    }
	}
	export class PublicationReview {
	    id: number;
	    status: string;
	    postId: number;
	    targetType: string;
	    targetId: number;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new PublicationReview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.status = source["status"];
	        this.postId = source["postId"];
	        this.targetType = source["targetType"];
	        this.targetId = source["targetId"];
	        this.reason = source["reason"];
	    }
	}
	export class MyPostDetail {
	    coverResourceId?: number;
	    id: number;
	    category: Category;
	    title: string;
	    isFeatured: boolean;
	    featuredAt?: string;
	    authorId: number;
	    authorName: string;
	    authorAvatar?: string;
	    authorTitle?: community.TitleBadge;
	    excerpt?: string;
	    createdAt: string;
	    replyCount: number;
	    resourceTypes: string[];
	    status: string;
	    review?: PublicationReview;
	    reviewReason?: string;
	    moderationReason?: string;
	    storageBytes: number;
	    updatedAt: string;
	    canEdit: boolean;
	    canDelete: boolean;
	    body: string;
	    bodyFormat: string;
	    bodyBlocks?: BodyBlock[];
	    resources: Resource[];
	    mentions?: MentionUser[];
	
	    static createFrom(source: any = {}) {
	        return new MyPostDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.coverResourceId = source["coverResourceId"];
	        this.id = source["id"];
	        this.category = this.convertValues(source["category"], Category);
	        this.title = source["title"];
	        this.isFeatured = source["isFeatured"];
	        this.featuredAt = source["featuredAt"];
	        this.authorId = source["authorId"];
	        this.authorName = source["authorName"];
	        this.authorAvatar = source["authorAvatar"];
	        this.authorTitle = this.convertValues(source["authorTitle"], community.TitleBadge);
	        this.excerpt = source["excerpt"];
	        this.createdAt = source["createdAt"];
	        this.replyCount = source["replyCount"];
	        this.resourceTypes = source["resourceTypes"];
	        this.status = source["status"];
	        this.review = this.convertValues(source["review"], PublicationReview);
	        this.reviewReason = source["reviewReason"];
	        this.moderationReason = source["moderationReason"];
	        this.storageBytes = source["storageBytes"];
	        this.updatedAt = source["updatedAt"];
	        this.canEdit = source["canEdit"];
	        this.canDelete = source["canDelete"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.bodyBlocks = this.convertValues(source["bodyBlocks"], BodyBlock);
	        this.resources = this.convertValues(source["resources"], Resource);
	        this.mentions = this.convertValues(source["mentions"], MentionUser);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MyPostListRequest {
	    sessionKey: string;
	    status?: string;
	    keyword?: string;
	    page: number;
	    pageSize: number;
	    force?: boolean;
	    snapshotOnly?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MyPostListRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.status = source["status"];
	        this.keyword = source["keyword"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.force = source["force"];
	        this.snapshotOnly = source["snapshotOnly"];
	    }
	}
	export class MyPostSummary {
	    coverResourceId?: number;
	    id: number;
	    category: Category;
	    title: string;
	    isFeatured: boolean;
	    featuredAt?: string;
	    authorId: number;
	    authorName: string;
	    authorAvatar?: string;
	    authorTitle?: community.TitleBadge;
	    excerpt?: string;
	    createdAt: string;
	    replyCount: number;
	    resourceTypes: string[];
	    status: string;
	    review?: PublicationReview;
	    reviewReason?: string;
	    moderationReason?: string;
	    storageBytes: number;
	    updatedAt: string;
	    canEdit: boolean;
	    canDelete: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MyPostSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.coverResourceId = source["coverResourceId"];
	        this.id = source["id"];
	        this.category = this.convertValues(source["category"], Category);
	        this.title = source["title"];
	        this.isFeatured = source["isFeatured"];
	        this.featuredAt = source["featuredAt"];
	        this.authorId = source["authorId"];
	        this.authorName = source["authorName"];
	        this.authorAvatar = source["authorAvatar"];
	        this.authorTitle = this.convertValues(source["authorTitle"], community.TitleBadge);
	        this.excerpt = source["excerpt"];
	        this.createdAt = source["createdAt"];
	        this.replyCount = source["replyCount"];
	        this.resourceTypes = source["resourceTypes"];
	        this.status = source["status"];
	        this.review = this.convertValues(source["review"], PublicationReview);
	        this.reviewReason = source["reviewReason"];
	        this.moderationReason = source["moderationReason"];
	        this.storageBytes = source["storageBytes"];
	        this.updatedAt = source["updatedAt"];
	        this.canEdit = source["canEdit"];
	        this.canDelete = source["canDelete"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MyPostPage {
	    page: number;
	    pageSize: number;
	    total: number;
	    list: MyPostSummary[];
	
	    static createFrom(source: any = {}) {
	        return new MyPostPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], MyPostSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class MyTitleItem {
	    code: string;
	    name: string;
	    category: string;
	    style: string;
	    icon?: string;
	    description: string;
	    coverImage?: string;
	    ornamentImage?: string;
	    ornamentPosition?: string;
	    unlocked: boolean;
	    equipped: boolean;
	    grantedAt?: string;
	    progressCurrent: number;
	    progressTarget: number;
	    progressUnit?: string;
	    sort: number;
	
	    static createFrom(source: any = {}) {
	        return new MyTitleItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.style = source["style"];
	        this.icon = source["icon"];
	        this.description = source["description"];
	        this.coverImage = source["coverImage"];
	        this.ornamentImage = source["ornamentImage"];
	        this.ornamentPosition = source["ornamentPosition"];
	        this.unlocked = source["unlocked"];
	        this.equipped = source["equipped"];
	        this.grantedAt = source["grantedAt"];
	        this.progressCurrent = source["progressCurrent"];
	        this.progressTarget = source["progressTarget"];
	        this.progressUnit = source["progressUnit"];
	        this.sort = source["sort"];
	    }
	}
	export class MyTitleCenter {
	    equipMode: string;
	    equippedTitleCode: string;
	    equippedTitle?: community.TitleBadge;
	    level: AuthorLevelSummary;
	    expRules: ExpRuleItem[];
	    items: MyTitleItem[];
	
	    static createFrom(source: any = {}) {
	        return new MyTitleCenter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.equipMode = source["equipMode"];
	        this.equippedTitleCode = source["equippedTitleCode"];
	        this.equippedTitle = this.convertValues(source["equippedTitle"], community.TitleBadge);
	        this.level = this.convertValues(source["level"], AuthorLevelSummary);
	        this.expRules = this.convertValues(source["expRules"], ExpRuleItem);
	        this.items = this.convertValues(source["items"], MyTitleItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class PostDetail {
	    coverResourceId?: number;
	    id: number;
	    category: Category;
	    title: string;
	    isFeatured: boolean;
	    featuredAt?: string;
	    authorId: number;
	    authorName: string;
	    authorAvatar?: string;
	    authorTitle?: community.TitleBadge;
	    excerpt?: string;
	    createdAt: string;
	    replyCount: number;
	    resourceTypes: string[];
	    body: string;
	    bodyFormat: string;
	    bodyBlocks?: BodyBlock[];
	    resources: Resource[];
	    mentions?: MentionUser[];
	
	    static createFrom(source: any = {}) {
	        return new PostDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.coverResourceId = source["coverResourceId"];
	        this.id = source["id"];
	        this.category = this.convertValues(source["category"], Category);
	        this.title = source["title"];
	        this.isFeatured = source["isFeatured"];
	        this.featuredAt = source["featuredAt"];
	        this.authorId = source["authorId"];
	        this.authorName = source["authorName"];
	        this.authorAvatar = source["authorAvatar"];
	        this.authorTitle = this.convertValues(source["authorTitle"], community.TitleBadge);
	        this.excerpt = source["excerpt"];
	        this.createdAt = source["createdAt"];
	        this.replyCount = source["replyCount"];
	        this.resourceTypes = source["resourceTypes"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.bodyBlocks = this.convertValues(source["bodyBlocks"], BodyBlock);
	        this.resources = this.convertValues(source["resources"], Resource);
	        this.mentions = this.convertValues(source["mentions"], MentionUser);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PostDetailRequest {
	    sessionKey: string;
	    postId: number;
	    force?: boolean;
	    snapshotOnly?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PostDetailRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.postId = source["postId"];
	        this.force = source["force"];
	        this.snapshotOnly = source["snapshotOnly"];
	    }
	}
	
	export class PostListRequest {
	    sessionKey: string;
	    categoryId: number;
	    authorId?: number;
	    keyword?: string;
	    onlyFeatured?: boolean;
	    page: number;
	    pageSize: number;
	    sort?: string;
	    force?: boolean;
	    snapshotOnly?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PostListRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.categoryId = source["categoryId"];
	        this.authorId = source["authorId"];
	        this.keyword = source["keyword"];
	        this.onlyFeatured = source["onlyFeatured"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.sort = source["sort"];
	        this.force = source["force"];
	        this.snapshotOnly = source["snapshotOnly"];
	    }
	}
	export class PostPage {
	    page: number;
	    pageSize: number;
	    total: number;
	    list: PostSummary[];
	
	    static createFrom(source: any = {}) {
	        return new PostPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], PostSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PostShareResult {
	    shareCode: string;
	    postId: number;
	    authorUsername: string;
	    sharePath: string;
	    shareUrl: string;
	    title: string;
	    categoryName: string;
	    copyText: string;
	
	    static createFrom(source: any = {}) {
	        return new PostShareResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.shareCode = source["shareCode"];
	        this.postId = source["postId"];
	        this.authorUsername = source["authorUsername"];
	        this.sharePath = source["sharePath"];
	        this.shareUrl = source["shareUrl"];
	        this.title = source["title"];
	        this.categoryName = source["categoryName"];
	        this.copyText = source["copyText"];
	    }
	}
	
	
	export class PublishBlueprintInput {
	    name: string;
	    blueprintCode: string;
	
	    static createFrom(source: any = {}) {
	        return new PublishBlueprintInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.blueprintCode = source["blueprintCode"];
	    }
	}
	export class PublishMediaSlot {
	    slot: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new PublishMediaSlot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.slot = source["slot"];
	        this.path = source["path"];
	    }
	}
	export class PublishModInput {
	    namespace?: string;
	    packageName?: string;
	    url?: string;
	    version?: string;
	
	    static createFrom(source: any = {}) {
	        return new PublishModInput(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.namespace = source["namespace"];
	        this.packageName = source["packageName"];
	        this.url = source["url"];
	        this.version = source["version"];
	    }
	}
	export class PublishPostRequest {
	    coverJpeg?: string;
	    sessionKey: string;
	    requestId: string;
	    categoryId: number;
	    title: string;
	    body: string;
	    bodyFormat: string;
	    blueprint?: PublishBlueprintInput;
	    blueprintFilePath?: string;
	    mod?: PublishModInput;
	    modFilePath?: string;
	    saveFilePath?: string;
	    media?: PublishMediaSlot[];
	
	    static createFrom(source: any = {}) {
	        return new PublishPostRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.coverJpeg = source["coverJpeg"];
	        this.sessionKey = source["sessionKey"];
	        this.requestId = source["requestId"];
	        this.categoryId = source["categoryId"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.blueprint = this.convertValues(source["blueprint"], PublishBlueprintInput);
	        this.blueprintFilePath = source["blueprintFilePath"];
	        this.mod = this.convertValues(source["mod"], PublishModInput);
	        this.modFilePath = source["modFilePath"];
	        this.saveFilePath = source["saveFilePath"];
	        this.media = this.convertValues(source["media"], PublishMediaSlot);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PublishReplyRequest {
	    sessionKey: string;
	    postId: number;
	    requestId: string;
	    body: string;
	    bodyFormat: string;
	    replyToReplyId?: number;
	    images?: PublishMediaSlot[];
	
	    static createFrom(source: any = {}) {
	        return new PublishReplyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.postId = source["postId"];
	        this.requestId = source["requestId"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.replyToReplyId = source["replyToReplyId"];
	        this.images = this.convertValues(source["images"], PublishMediaSlot);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Reply {
	    id: number;
	    postId: number;
	    rootReplyId: number;
	    replyToReplyId: number;
	    authorId: number;
	    authorName: string;
	    authorAvatar?: string;
	    authorTitle?: community.TitleBadge;
	    createdAt: string;
	    body: string;
	    bodyFormat: string;
	    bodyBlocks?: BodyBlock[];
	    resources?: Resource[];
	    mentions?: MentionUser[];
	    subReplyCount?: number;
	    subReplies?: Reply[];
	    review?: PublicationReview;
	
	    static createFrom(source: any = {}) {
	        return new Reply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.postId = source["postId"];
	        this.rootReplyId = source["rootReplyId"];
	        this.replyToReplyId = source["replyToReplyId"];
	        this.authorId = source["authorId"];
	        this.authorName = source["authorName"];
	        this.authorAvatar = source["authorAvatar"];
	        this.authorTitle = this.convertValues(source["authorTitle"], community.TitleBadge);
	        this.createdAt = source["createdAt"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.bodyBlocks = this.convertValues(source["bodyBlocks"], BodyBlock);
	        this.resources = this.convertValues(source["resources"], Resource);
	        this.mentions = this.convertValues(source["mentions"], MentionUser);
	        this.subReplyCount = source["subReplyCount"];
	        this.subReplies = this.convertValues(source["subReplies"], Reply);
	        this.review = this.convertValues(source["review"], PublicationReview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReplyChildrenRequest {
	    sessionKey: string;
	    postId: number;
	    replyId: number;
	    page: number;
	    pageSize: number;
	    force?: boolean;
	    snapshotOnly?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ReplyChildrenRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.postId = source["postId"];
	        this.replyId = source["replyId"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.force = source["force"];
	        this.snapshotOnly = source["snapshotOnly"];
	    }
	}
	
	export class ReplyListRequest {
	    sessionKey: string;
	    postId: number;
	    page: number;
	    pageSize: number;
	    force?: boolean;
	    snapshotOnly?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ReplyListRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.postId = source["postId"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.force = source["force"];
	        this.snapshotOnly = source["snapshotOnly"];
	    }
	}
	export class ReplyLocateRequest {
	    sessionKey: string;
	    postId: number;
	    replyId: number;
	    pageSize: number;
	    childPageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new ReplyLocateRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.postId = source["postId"];
	        this.replyId = source["replyId"];
	        this.pageSize = source["pageSize"];
	        this.childPageSize = source["childPageSize"];
	    }
	}
	export class ReplyLocation {
	    postId: number;
	    replyId: number;
	    rootReplyId: number;
	    page: number;
	    childPage: number;
	
	    static createFrom(source: any = {}) {
	        return new ReplyLocation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.postId = source["postId"];
	        this.replyId = source["replyId"];
	        this.rootReplyId = source["rootReplyId"];
	        this.page = source["page"];
	        this.childPage = source["childPage"];
	    }
	}
	export class ReplyPage {
	    page: number;
	    pageSize: number;
	    total: number;
	    list: Reply[];
	
	    static createFrom(source: any = {}) {
	        return new ReplyPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], Reply);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReportRequest {
	    sessionKey: string;
	    targetType: string;
	    targetId: number;
	    reason: string;
	
	    static createFrom(source: any = {}) {
	        return new ReportRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.targetType = source["targetType"];
	        this.targetId = source["targetId"];
	        this.reason = source["reason"];
	    }
	}
	
	export class ResourceActionRequest {
	    sessionKey: string;
	    resourceId: number;
	
	    static createFrom(source: any = {}) {
	        return new ResourceActionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.resourceId = source["resourceId"];
	    }
	}
	export class ResourceImportResult {
	    message: string;
	    name: string;
	    type: string;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new ResourceImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.message = source["message"];
	        this.name = source["name"];
	        this.type = source["type"];
	        this.source = source["source"];
	    }
	}
	export class SaveLocalDraftRequest {
	    sessionKey: string;
	    id: number;
	    categoryId: number;
	    title: string;
	    body: string;
	    coverJpeg?: string;
	    bindingsJson: string;
	    resourceSummary: string;
	
	    static createFrom(source: any = {}) {
	        return new SaveLocalDraftRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.id = source["id"];
	        this.categoryId = source["categoryId"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.coverJpeg = source["coverJpeg"];
	        this.bindingsJson = source["bindingsJson"];
	        this.resourceSummary = source["resourceSummary"];
	    }
	}
	
	export class SessionRequest {
	    sessionKey: string;
	    force?: boolean;
	    snapshotOnly?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SessionRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.force = source["force"];
	        this.snapshotOnly = source["snapshotOnly"];
	    }
	}
	export class ShareResolveResult {
	    shareCode: string;
	    postId: number;
	    authorUsername: string;
	
	    static createFrom(source: any = {}) {
	        return new ShareResolveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.shareCode = source["shareCode"];
	        this.postId = source["postId"];
	        this.authorUsername = source["authorUsername"];
	    }
	}
	export class StageDroppedImagesRequest {
	    files: DroppedImageFileInput[];
	    maxCount: number;
	
	    static createFrom(source: any = {}) {
	        return new StageDroppedImagesRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = this.convertValues(source["files"], DroppedImageFileInput);
	        this.maxCount = source["maxCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TitleStylesheet {
	    version: string;
	    css: string;
	
	    static createFrom(source: any = {}) {
	        return new TitleStylesheet(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.css = source["css"];
	    }
	}
	export class UpdatePostRequest {
	    sessionKey: string;
	    postId: number;
	    requestId: string;
	    categoryId: number;
	    title: string;
	    body: string;
	    bodyFormat: string;
	    coverAction: string;
	    coverJpeg?: string;
	    blueprint?: PublishBlueprintInput;
	    blueprintFilePath?: string;
	    mod?: PublishModInput;
	    modFilePath?: string;
	    saveFilePath?: string;
	    keepResourceIds?: number[];
	    media?: PublishMediaSlot[];
	
	    static createFrom(source: any = {}) {
	        return new UpdatePostRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.postId = source["postId"];
	        this.requestId = source["requestId"];
	        this.categoryId = source["categoryId"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.coverAction = source["coverAction"];
	        this.coverJpeg = source["coverJpeg"];
	        this.blueprint = this.convertValues(source["blueprint"], PublishBlueprintInput);
	        this.blueprintFilePath = source["blueprintFilePath"];
	        this.mod = this.convertValues(source["mod"], PublishModInput);
	        this.modFilePath = source["modFilePath"];
	        this.saveFilePath = source["saveFilePath"];
	        this.keepResourceIds = source["keepResourceIds"];
	        this.media = this.convertValues(source["media"], PublishMediaSlot);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class UpdatePostResult {
	    id: number;
	    status: string;
	    review?: PublicationReview;
	
	    static createFrom(source: any = {}) {
	        return new UpdatePostResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.status = source["status"];
	        this.review = this.convertValues(source["review"], PublicationReview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class UploadMyBannerRequest {
	    sessionKey: string;
	    fileName?: string;
	    contentBase64: string;
	
	    static createFrom(source: any = {}) {
	        return new UploadMyBannerRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.fileName = source["fileName"];
	        this.contentBase64 = source["contentBase64"];
	    }
	}

}

export namespace forward {
	
	export class LocalPort {
	    label: string;
	    proto: string;
	    address: string;
	
	    static createFrom(source: any = {}) {
	        return new LocalPort(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.proto = source["proto"];
	        this.address = source["address"];
	    }
	}
	export class TargetState {
	    index: number;
	    proto: string;
	    port: number;
	    address: string;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new TargetState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.proto = source["proto"];
	        this.port = source["port"];
	        this.address = source["address"];
	        this.status = source["status"];
	    }
	}

}

export namespace logging {
	
	export class Entry {
	    id: string;
	    schemaVersion: number;
	    action: string;
	    level: string;
	    source: string;
	    reason: string;
	    namespace: string;
	    data: Record<string, any>;
	    time: string;
	    handler: string;
	    sessionId: string;
	    operationId: string;
	    appVersion: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.schemaVersion = source["schemaVersion"];
	        this.action = source["action"];
	        this.level = source["level"];
	        this.source = source["source"];
	        this.reason = source["reason"];
	        this.namespace = source["namespace"];
	        this.data = source["data"];
	        this.time = source["time"];
	        this.handler = source["handler"];
	        this.sessionId = source["sessionId"];
	        this.operationId = source["operationId"];
	        this.appVersion = source["appVersion"];
	    }
	}

}

export namespace modDependence {
	
	export class RemoteModDependencyDTO {
	    key: string;
	    source: string;
	    sourceDependencyId: string;
	    namespace: string;
	    name: string;
	    displayName: string;
	    version: string;
	    description: string;
	    downloadUrl: string;
	    packageUrl: string;
	    artifactKind: string;
	    localPath: string;
	    raw: string;
	    deprecated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RemoteModDependencyDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.source = source["source"];
	        this.sourceDependencyId = source["sourceDependencyId"];
	        this.namespace = source["namespace"];
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.version = source["version"];
	        this.description = source["description"];
	        this.downloadUrl = source["downloadUrl"];
	        this.packageUrl = source["packageUrl"];
	        this.artifactKind = source["artifactKind"];
	        this.localPath = source["localPath"];
	        this.raw = source["raw"];
	        this.deprecated = source["deprecated"];
	    }
	}
	export class RemoteModPackageDTO {
	    key: string;
	    source: string;
	    sourcePackageId: string;
	    namespace: string;
	    name: string;
	    displayName: string;
	    version: string;
	    description: string;
	    author: string;
	    downloadUrl: string;
	    packageUrl: string;
	    coverUrl: string;
	    downloadCount: number;
	    dependencyCount: number;
	    packageSize: number;
	    tags: string[];
	    gameVersions: any;
	    trustworthiness: number;
	    updateTime: string;
	    deprecated: boolean;
	    artifactKind: string;
	    localPath: string;
	    dependencies: RemoteModDependencyDTO[];
	    rawDependencySource: string;
	
	    static createFrom(source: any = {}) {
	        return new RemoteModPackageDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.source = source["source"];
	        this.sourcePackageId = source["sourcePackageId"];
	        this.namespace = source["namespace"];
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.version = source["version"];
	        this.description = source["description"];
	        this.author = source["author"];
	        this.downloadUrl = source["downloadUrl"];
	        this.packageUrl = source["packageUrl"];
	        this.coverUrl = source["coverUrl"];
	        this.downloadCount = source["downloadCount"];
	        this.dependencyCount = source["dependencyCount"];
	        this.packageSize = source["packageSize"];
	        this.tags = source["tags"];
	        this.gameVersions = source["gameVersions"];
	        this.trustworthiness = source["trustworthiness"];
	        this.updateTime = source["updateTime"];
	        this.deprecated = source["deprecated"];
	        this.artifactKind = source["artifactKind"];
	        this.localPath = source["localPath"];
	        this.dependencies = this.convertValues(source["dependencies"], RemoteModDependencyDTO);
	        this.rawDependencySource = source["rawDependencySource"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RemotePackageListData {
	    list: RemoteModPackageDTO[];
	    total: number;
	    page: number;
	    pageSize: number;
	    source: string;
	
	    static createFrom(source: any = {}) {
	        return new RemotePackageListData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.list = this.convertValues(source["list"], RemoteModPackageDTO);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.source = source["source"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace modTranslation {
	
	export class Item {
	    status: string;
	    reason: string;
	    data: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.status = source["status"];
	        this.reason = source["reason"];
	        this.data = source["data"];
	    }
	}
	export class BatchData {
	    items: Item[];
	
	    static createFrom(source: any = {}) {
	        return new BatchData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], Item);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace multiplayer {
	
	export class AccountView {
	    headerImg?: string;
	    loggedIn: boolean;
	    userId: number;
	    nickname: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.headerImg = source["headerImg"];
	        this.loggedIn = source["loggedIn"];
	        this.userId = source["userId"];
	        this.nickname = source["nickname"];
	    }
	}
	export class ActionResult {
	    code: number;
	    msg: string;
	    data: any;
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.msg = source["msg"];
	        this.data = source["data"];
	    }
	}
	export class Capabilities {
	    relayAdmissionEvents: boolean;
	    managementEvents: boolean;
	    nativeDcutr: boolean;
	    relayV2: boolean;
	    relayFallback: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Capabilities(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relayAdmissionEvents = source["relayAdmissionEvents"];
	        this.managementEvents = source["managementEvents"];
	        this.nativeDcutr = source["nativeDcutr"];
	        this.relayV2 = source["relayV2"];
	        this.relayFallback = source["relayFallback"];
	    }
	}
	export class ConnectionView {
	    lastErrorMessage: string;
	    state: string;
	    lastErrorCode: number;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lastErrorMessage = source["lastErrorMessage"];
	        this.state = source["state"];
	        this.lastErrorCode = source["lastErrorCode"];
	    }
	}
	export class GamePortDeclaration {
	    proto: string;
	    port: number;
	
	    static createFrom(source: any = {}) {
	        return new GamePortDeclaration(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.proto = source["proto"];
	        this.port = source["port"];
	    }
	}
	export class GamePortPreset {
	    id: string;
	    name: string;
	    available: boolean;
	    reason: string;
	    ports: GamePortDeclaration[];
	
	    static createFrom(source: any = {}) {
	        return new GamePortPreset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.available = source["available"];
	        this.reason = source["reason"];
	        this.ports = this.convertValues(source["ports"], GamePortDeclaration);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InviteView {
	    code: string;
	    link: string;
	    expiresAtMs: number;
	
	    static createFrom(source: any = {}) {
	        return new InviteView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.link = source["link"];
	        this.expiresAtMs = source["expiresAtMs"];
	    }
	}
	export class LinkState {
	    state: string;
	    path: string;
	    ipFamily: string;
	    rttMs: number;
	    error: number;
	
	    static createFrom(source: any = {}) {
	        return new LinkState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.path = source["path"];
	        this.ipFamily = source["ipFamily"];
	        this.rttMs = source["rttMs"];
	        this.error = source["error"];
	    }
	}
	export class LinkView {
	    userId: number;
	    state: string;
	    path: string;
	    ipFamily: string;
	    rttMs: number;
	    error: number;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new LinkView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.userId = source["userId"];
	        this.state = source["state"];
	        this.path = source["path"];
	        this.ipFamily = source["ipFamily"];
	        this.rttMs = source["rttMs"];
	        this.error = source["error"];
	        this.detail = source["detail"];
	    }
	}
	export class LobbyListRequest {
	    page: number;
	    pageSize: number;
	    keyword: string;
	    sort: string;
	    order: string;
	
	    static createFrom(source: any = {}) {
	        return new LobbyListRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.keyword = source["keyword"];
	        this.sort = source["sort"];
	        this.order = source["order"];
	    }
	}
	export class PortDecl {
	    proto: string;
	    port: number;
	    count: number;
	    label: string;
	
	    static createFrom(source: any = {}) {
	        return new PortDecl(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.proto = source["proto"];
	        this.port = source["port"];
	        this.count = source["count"];
	        this.label = source["label"];
	    }
	}
	export class RoomSummary {
	    hostHeaderImg?: string;
	    roomId: string;
	    name: string;
	    hostNickname: string;
	    memberCount: number;
	    maxMembers: number;
	    hasPassword: boolean;
	    ports: PortDecl[];
	    createdAtMs: number;
	
	    static createFrom(source: any = {}) {
	        return new RoomSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hostHeaderImg = source["hostHeaderImg"];
	        this.roomId = source["roomId"];
	        this.name = source["name"];
	        this.hostNickname = source["hostNickname"];
	        this.memberCount = source["memberCount"];
	        this.maxMembers = source["maxMembers"];
	        this.hasPassword = source["hasPassword"];
	        this.ports = this.convertValues(source["ports"], PortDecl);
	        this.createdAtMs = source["createdAtMs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LobbyView {
	    watching: boolean;
	    total: number;
	    list: RoomSummary[];
	
	    static createFrom(source: any = {}) {
	        return new LobbyView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.watching = source["watching"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], RoomSummary);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Member {
	    headerImg?: string;
	    userId: number;
	    nickname: string;
	    peerId: string;
	    joinedAtMs: number;
	    link?: LinkState;
	
	    static createFrom(source: any = {}) {
	        return new Member(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.headerImg = source["headerImg"];
	        this.userId = source["userId"];
	        this.nickname = source["nickname"];
	        this.peerId = source["peerId"];
	        this.joinedAtMs = source["joinedAtMs"];
	        this.link = this.convertValues(source["link"], LinkState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NetworkView {
	    upnp: boolean;
	    ipv6: boolean;
	    autoNatReachability: string;
	    observedAddrs: string[];
	    reportedAddrs: p2p.ClassifiedAddr[];
	    observed: p2p.ClassifiedAddr[];
	    observeErrors: string[];
	    hostAddrs: p2p.ClassifiedAddr[];
	    hostNoPublic: boolean;
	    firewallRule: boolean;
	    targets: forward.TargetState[];
	
	    static createFrom(source: any = {}) {
	        return new NetworkView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.upnp = source["upnp"];
	        this.ipv6 = source["ipv6"];
	        this.autoNatReachability = source["autoNatReachability"];
	        this.observedAddrs = source["observedAddrs"];
	        this.reportedAddrs = this.convertValues(source["reportedAddrs"], p2p.ClassifiedAddr);
	        this.observed = this.convertValues(source["observed"], p2p.ClassifiedAddr);
	        this.observeErrors = source["observeErrors"];
	        this.hostAddrs = this.convertValues(source["hostAddrs"], p2p.ClassifiedAddr);
	        this.hostNoPublic = source["hostNoPublic"];
	        this.firewallRule = source["firewallRule"];
	        this.targets = this.convertValues(source["targets"], forward.TargetState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NoticeView {
	    code: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new NoticeView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	    }
	}
	
	export class RelayAdmissionView {
	    sessionId: string;
	    roomId: string;
	    stage: string;
	    status: string;
	    errorCode: number;
	    relayPeerId: string;
	    atMs: number;
	    retrying: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RelayAdmissionView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.roomId = source["roomId"];
	        this.stage = source["stage"];
	        this.status = source["status"];
	        this.errorCode = source["errorCode"];
	        this.relayPeerId = source["relayPeerId"];
	        this.atMs = source["atMs"];
	        this.retrying = source["retrying"];
	    }
	}
	export class RoomCreateRequest {
	    name: string;
	    visibility: string;
	    password: string;
	    maxMembers: number;
	    ports: PortDecl[];
	
	    static createFrom(source: any = {}) {
	        return new RoomCreateRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.visibility = source["visibility"];
	        this.password = source["password"];
	        this.maxMembers = source["maxMembers"];
	        this.ports = this.convertValues(source["ports"], PortDecl);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RoomHost {
	    headerImg?: string;
	    userId: number;
	    nickname: string;
	    peerId: string;
	
	    static createFrom(source: any = {}) {
	        return new RoomHost(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.headerImg = source["headerImg"];
	        this.userId = source["userId"];
	        this.nickname = source["nickname"];
	        this.peerId = source["peerId"];
	    }
	}
	export class RoomJoinRequest {
	    roomId: string;
	    inviteCode: string;
	    password: string;
	
	    static createFrom(source: any = {}) {
	        return new RoomJoinRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.roomId = source["roomId"];
	        this.inviteCode = source["inviteCode"];
	        this.password = source["password"];
	    }
	}
	export class RoomResolveRequest {
	    roomId: string;
	    inviteCode: string;
	
	    static createFrom(source: any = {}) {
	        return new RoomResolveRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.roomId = source["roomId"];
	        this.inviteCode = source["inviteCode"];
	    }
	}
	export class RoomSnapshot {
	    roomId: string;
	    revision: number;
	    name: string;
	    visibility: string;
	    hasPassword: boolean;
	    maxMembers: number;
	    ports: PortDecl[];
	    createdAtMs: number;
	    host: RoomHost;
	    members: Member[];
	
	    static createFrom(source: any = {}) {
	        return new RoomSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.roomId = source["roomId"];
	        this.revision = source["revision"];
	        this.name = source["name"];
	        this.visibility = source["visibility"];
	        this.hasPassword = source["hasPassword"];
	        this.maxMembers = source["maxMembers"];
	        this.ports = this.convertValues(source["ports"], PortDecl);
	        this.createdAtMs = source["createdAtMs"];
	        this.host = this.convertValues(source["host"], RoomHost);
	        this.members = this.convertValues(source["members"], Member);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class RoomView {
	    snapshot: RoomSnapshot;
	    role: string;
	    invite?: InviteView;
	
	    static createFrom(source: any = {}) {
	        return new RoomView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.snapshot = this.convertValues(source["snapshot"], RoomSnapshot);
	        this.role = source["role"];
	        this.invite = this.convertValues(source["invite"], InviteView);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SessionLimits {
	    maxMembers: number;
	    maxPorts: number;
	    punchRounds: number;
	
	    static createFrom(source: any = {}) {
	        return new SessionLimits(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.maxMembers = source["maxMembers"];
	        this.maxPorts = source["maxPorts"];
	        this.punchRounds = source["punchRounds"];
	    }
	}
	export class SessionPolicy {
	    revision: number;
	    admissionEnabled: boolean;
	    maintenance: boolean;
	    message: string;
	    maxMembers: number;
	
	    static createFrom(source: any = {}) {
	        return new SessionPolicy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.admissionEnabled = source["admissionEnabled"];
	        this.maintenance = source["maintenance"];
	        this.message = source["message"];
	        this.maxMembers = source["maxMembers"];
	    }
	}
	export class SessionView {
	    policy?: SessionPolicy;
	    sessionId: string;
	    peerId: string;
	    listenPort: number;
	    limits: SessionLimits;
	    capabilities: Capabilities;
	    relays: p2p.RelayState[];
	
	    static createFrom(source: any = {}) {
	        return new SessionView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.policy = this.convertValues(source["policy"], SessionPolicy);
	        this.sessionId = source["sessionId"];
	        this.peerId = source["peerId"];
	        this.listenPort = source["listenPort"];
	        this.limits = this.convertValues(source["limits"], SessionLimits);
	        this.capabilities = this.convertValues(source["capabilities"], Capabilities);
	        this.relays = this.convertValues(source["relays"], p2p.RelayState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class State {
	    relayAdmission?: RelayAdmissionView;
	    notice?: NoticeView;
	    stateRevision: number;
	    connection: ConnectionView;
	    account: AccountView;
	    session?: SessionView;
	    lobby: LobbyView;
	    room?: RoomView;
	    links: LinkView[];
	    localPorts: forward.LocalPort[];
	    network: NetworkView;
	    pending: string[];
	
	    static createFrom(source: any = {}) {
	        return new State(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.relayAdmission = this.convertValues(source["relayAdmission"], RelayAdmissionView);
	        this.notice = this.convertValues(source["notice"], NoticeView);
	        this.stateRevision = source["stateRevision"];
	        this.connection = this.convertValues(source["connection"], ConnectionView);
	        this.account = this.convertValues(source["account"], AccountView);
	        this.session = this.convertValues(source["session"], SessionView);
	        this.lobby = this.convertValues(source["lobby"], LobbyView);
	        this.room = this.convertValues(source["room"], RoomView);
	        this.links = this.convertValues(source["links"], LinkView);
	        this.localPorts = this.convertValues(source["localPorts"], forward.LocalPort);
	        this.network = this.convertValues(source["network"], NetworkView);
	        this.pending = source["pending"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace notification {
	
	export class InboxDetail {
	    action?: string;
	    actorName?: string;
	    actorAvatar?: string;
	    reason?: string;
	    expiresAt?: string;
	    permanent?: boolean;
	    targetTitle?: string;
	
	    static createFrom(source: any = {}) {
	        return new InboxDetail(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.actorName = source["actorName"];
	        this.actorAvatar = source["actorAvatar"];
	        this.reason = source["reason"];
	        this.expiresAt = source["expiresAt"];
	        this.permanent = source["permanent"];
	        this.targetTitle = source["targetTitle"];
	    }
	}
	export class InboxEntry {
	    ID: string;
	    title: string;
	    body: string;
	    summary?: string;
	    templateCode?: string;
	    bizType: string;
	    bizID: string;
	    detail?: InboxDetail;
	    readAt: string;
	    recalledAt: string;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new InboxEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.summary = source["summary"];
	        this.templateCode = source["templateCode"];
	        this.bizType = source["bizType"];
	        this.bizID = source["bizID"];
	        this.detail = this.convertValues(source["detail"], InboxDetail);
	        this.readAt = source["readAt"];
	        this.recalledAt = source["recalledAt"];
	        this.createdAt = source["createdAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class InboxPage {
	    page: number;
	    pageSize: number;
	    total: number;
	    list: InboxEntry[];
	
	    static createFrom(source: any = {}) {
	        return new InboxPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], InboxEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace p2p {
	
	export class ClassifiedAddr {
	    addr: string;
	    display: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new ClassifiedAddr(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.addr = source["addr"];
	        this.display = source["display"];
	        this.kind = source["kind"];
	    }
	}
	export class RelayState {
	    peerId: string;
	    expiresAtMs: number;
	    limitDurationSeconds: number;
	    limitDataBytes: number;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new RelayState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.peerId = source["peerId"];
	        this.expiresAtMs = source["expiresAtMs"];
	        this.limitDurationSeconds = source["limitDurationSeconds"];
	        this.limitDataBytes = source["limitDataBytes"];
	        this.error = source["error"];
	    }
	}

}

export namespace preview {
	
	export class Point2 {
	    x: number;
	    y: number;
	
	    static createFrom(source: any = {}) {
	        return new Point2(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	    }
	}
	export class Area {
	    index: number;
	    parentIndex: number;
	    tropicAnchor: number;
	    areaSegments: number;
	    anchorLocalOffset: Point2;
	    size: Point2;
	
	    static createFrom(source: any = {}) {
	        return new Area(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.parentIndex = source["parentIndex"];
	        this.tropicAnchor = source["tropicAnchor"];
	        this.areaSegments = source["areaSegments"];
	        this.anchorLocalOffset = this.convertValues(source["anchorLocalOffset"], Point2);
	        this.size = this.convertValues(source["size"], Point2);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Building {
	    index: number;
	    isTemporary: boolean;
	    itemId: number;
	    modelIndex: number;
	    areaIndex: number;
	    localOffset: blueprint.Point;
	    localOffset2: blueprint.Point;
	    yaw: number;
	    yaw2: number;
	    tilt: number;
	    tilt2: number;
	    pitch: number;
	    pitch2: number;
	    inputObjectId?: string;
	    outputObjectId?: string;
	    inputFromSlot: number;
	    outputToSlot: number;
	    productionIndex: number;
	    recipeId?: number;
	    iconItemId?: number;
	    iconRole?: string;
	
	    static createFrom(source: any = {}) {
	        return new Building(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.isTemporary = source["isTemporary"];
	        this.itemId = source["itemId"];
	        this.modelIndex = source["modelIndex"];
	        this.areaIndex = source["areaIndex"];
	        this.localOffset = this.convertValues(source["localOffset"], blueprint.Point);
	        this.localOffset2 = this.convertValues(source["localOffset2"], blueprint.Point);
	        this.yaw = source["yaw"];
	        this.yaw2 = source["yaw2"];
	        this.tilt = source["tilt"];
	        this.tilt2 = source["tilt2"];
	        this.pitch = source["pitch"];
	        this.pitch2 = source["pitch2"];
	        this.inputObjectId = source["inputObjectId"];
	        this.outputObjectId = source["outputObjectId"];
	        this.inputFromSlot = source["inputFromSlot"];
	        this.outputToSlot = source["outputToSlot"];
	        this.productionIndex = source["productionIndex"];
	        this.recipeId = source["recipeId"];
	        this.iconItemId = source["iconItemId"];
	        this.iconRole = source["iconRole"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Operation {
	    type: string;
	    objectId: string;
	    building?: Building;
	
	    static createFrom(source: any = {}) {
	        return new Operation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.objectId = source["objectId"];
	        this.building = this.convertValues(source["building"], Building);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace progressjournal {
	
	export class Page {
	    events: build.Progress[];
	    next: number;
	    complete: boolean;
	    incomplete: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Page(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.events = this.convertValues(source["events"], build.Progress);
	        this.next = source["next"];
	        this.complete = source["complete"];
	        this.incomplete = source["incomplete"];
	        this.message = source["message"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace quant {
	
	export class ExactNumber {
	    numerator: string;
	    denominator: string;
	    decimal: string;
	
	    static createFrom(source: any = {}) {
	        return new ExactNumber(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.numerator = source["numerator"];
	        this.denominator = source["denominator"];
	        this.decimal = source["decimal"];
	    }
	}
	export class ByproductBalance {
	    itemId: number;
	    name: string;
	    producedPerMinute: number;
	    producedExact?: ExactNumber;
	    consumedPerMinute: number;
	    consumedExact?: ExactNumber;
	    importedPerMinute: number;
	    importedExact?: ExactNumber;
	    targetPerMinute: number;
	    targetExact?: ExactNumber;
	    surplusPerMinute: number;
	    surplusExact?: ExactNumber;
	
	    static createFrom(source: any = {}) {
	        return new ByproductBalance(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.producedPerMinute = source["producedPerMinute"];
	        this.producedExact = this.convertValues(source["producedExact"], ExactNumber);
	        this.consumedPerMinute = source["consumedPerMinute"];
	        this.consumedExact = this.convertValues(source["consumedExact"], ExactNumber);
	        this.importedPerMinute = source["importedPerMinute"];
	        this.importedExact = this.convertValues(source["importedExact"], ExactNumber);
	        this.targetPerMinute = source["targetPerMinute"];
	        this.targetExact = this.convertValues(source["targetExact"], ExactNumber);
	        this.surplusPerMinute = source["surplusPerMinute"];
	        this.surplusExact = this.convertValues(source["surplusExact"], ExactNumber);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ItemCost {
	    cost: number;
	    costExact?: string;
	    enabled: boolean;
	    cumulative: boolean;
	    overflowCost: number;
	    overflowCostExact?: string;
	
	    static createFrom(source: any = {}) {
	        return new ItemCost(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cost = source["cost"];
	        this.costExact = source["costExact"];
	        this.enabled = source["enabled"];
	        this.cumulative = source["cumulative"];
	        this.overflowCost = source["overflowCost"];
	        this.overflowCostExact = source["overflowCostExact"];
	    }
	}
	export class CostWeight {
	    space?: number;
	    spaceExact?: string;
	    power?: number;
	    powerExact?: string;
	    buildingCost?: Record<string, number>;
	    buildingCostExact?: Record<string, string>;
	    itemExtraCost?: Record<string, ItemCost>;
	
	    static createFrom(source: any = {}) {
	        return new CostWeight(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.space = source["space"];
	        this.spaceExact = source["spaceExact"];
	        this.power = source["power"];
	        this.powerExact = source["powerExact"];
	        this.buildingCost = source["buildingCost"];
	        this.buildingCostExact = source["buildingCostExact"];
	        this.itemExtraCost = this.convertValues(source["itemExtraCost"], ItemCost, true);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DatasetInfo {
	    key: string;
	    name: string;
	    gameVersion: string;
	    dataVersion: string;
	    itemCount: number;
	    recipeCount: number;
	
	    static createFrom(source: any = {}) {
	        return new DatasetInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.gameVersion = source["gameVersion"];
	        this.dataVersion = source["dataVersion"];
	        this.itemCount = source["itemCount"];
	        this.recipeCount = source["recipeCount"];
	    }
	}
	export class DerivedTarget {
	    itemId: number;
	    name: string;
	    ratePerMinute: number;
	    exact?: ExactNumber;
	
	    static createFrom(source: any = {}) {
	        return new DerivedTarget(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.exact = this.convertValues(source["exact"], ExactNumber);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class FixedSupply {
	    itemId: number;
	    ratePerMinute: number;
	    rateExact?: string;
	    exact?: ExactNumber;
	    mode?: string;
	
	    static createFrom(source: any = {}) {
	        return new FixedSupply(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.rateExact = source["rateExact"];
	        this.exact = this.convertValues(source["exact"], ExactNumber);
	        this.mode = source["mode"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class FlowBalance {
	    itemId: number;
	    supplyPerMinute: number;
	    supplyExact?: ExactNumber;
	    demandPerMinute: number;
	    demandExact?: ExactNumber;
	    differencePerMinute: number;
	    differenceExact?: ExactNumber;
	
	    static createFrom(source: any = {}) {
	        return new FlowBalance(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.supplyPerMinute = source["supplyPerMinute"];
	        this.supplyExact = this.convertValues(source["supplyExact"], ExactNumber);
	        this.demandPerMinute = source["demandPerMinute"];
	        this.demandExact = this.convertValues(source["demandExact"], ExactNumber);
	        this.differencePerMinute = source["differencePerMinute"];
	        this.differenceExact = this.convertValues(source["differenceExact"], ExactNumber);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class FlowComponent {
	    id: string;
	    nodeIds: string[];
	    level: number;
	    cyclic: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FlowComponent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.nodeIds = source["nodeIds"];
	        this.level = source["level"];
	        this.cyclic = source["cyclic"];
	    }
	}
	export class FlowEdge {
	    edgeId: string;
	    itemId: number;
	    sourceNodeId: string;
	    targetNodeId: string;
	    ratePerMinute: number;
	    exact?: ExactNumber;
	    flowKind: string;
	    consumptionTier?: number;
	    consumptionOrder?: number;
	
	    static createFrom(source: any = {}) {
	        return new FlowEdge(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.edgeId = source["edgeId"];
	        this.itemId = source["itemId"];
	        this.sourceNodeId = source["sourceNodeId"];
	        this.targetNodeId = source["targetNodeId"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.exact = this.convertValues(source["exact"], ExactNumber);
	        this.flowKind = source["flowKind"];
	        this.consumptionTier = source["consumptionTier"];
	        this.consumptionOrder = source["consumptionOrder"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class FlowNode {
	    id: string;
	    kind: string;
	    itemId: number;
	    productionIndex: number;
	    level: number;
	    componentId: string;
	
	    static createFrom(source: any = {}) {
	        return new FlowNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.itemId = source["itemId"];
	        this.productionIndex = source["productionIndex"];
	        this.level = source["level"];
	        this.componentId = source["componentId"];
	    }
	}
	export class FlowGraph {
	    nodes: FlowNode[];
	    edges: FlowEdge[];
	    components: FlowComponent[];
	    productionOrder: number[];
	    balances: FlowBalance[];
	    digest: string;
	
	    static createFrom(source: any = {}) {
	        return new FlowGraph(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nodes = this.convertValues(source["nodes"], FlowNode);
	        this.edges = this.convertValues(source["edges"], FlowEdge);
	        this.components = this.convertValues(source["components"], FlowComponent);
	        this.productionOrder = source["productionOrder"];
	        this.balances = this.convertValues(source["balances"], FlowBalance);
	        this.digest = source["digest"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Item {
	    id: number;
	    name: string;
	    type: number;
	    gridIndex: number;
	    speed: number;
	    space: number;
	    workEnergyPerTick: number;
	    idleEnergyPerTick: number;
	    modelIndex: number;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.type = source["type"];
	        this.gridIndex = source["gridIndex"];
	        this.speed = source["speed"];
	        this.space = source["space"];
	        this.workEnergyPerTick = source["workEnergyPerTick"];
	        this.idleEnergyPerTick = source["idleEnergyPerTick"];
	        this.modelIndex = source["modelIndex"];
	    }
	}
	
	export class ItemRate {
	    itemId: number;
	    name: string;
	    ratePerMinute: number;
	    exact?: ExactNumber;
	
	    static createFrom(source: any = {}) {
	        return new ItemRate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.exact = this.convertValues(source["exact"], ExactNumber);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class NaturalProduction {
	    targetItem: string;
	    recipeChoice: number;
	    building: number;
	    machineCount: number;
	    productionMode: number;
	    increasePoints: number;
	
	    static createFrom(source: any = {}) {
	        return new NaturalProduction(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetItem = source["targetItem"];
	        this.recipeChoice = source["recipeChoice"];
	        this.building = source["building"];
	        this.machineCount = source["machineCount"];
	        this.productionMode = source["productionMode"];
	        this.increasePoints = source["increasePoints"];
	    }
	}
	export class PinnedRecipe {
	    recipeId: number;
	    mainItemId: number;
	    machineCount?: number;
	    machineCountExact?: string;
	    ratePerMinute?: number;
	    rateExact?: string;
	    exact?: ExactNumber;
	    deliverProduct?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PinnedRecipe(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recipeId = source["recipeId"];
	        this.mainItemId = source["mainItemId"];
	        this.machineCount = source["machineCount"];
	        this.machineCountExact = source["machineCountExact"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.rateExact = source["rateExact"];
	        this.exact = this.convertValues(source["exact"], ExactNumber);
	        this.deliverProduct = source["deliverProduct"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProductionCapacity {
	    basis: string;
	    outputPerMinute: number;
	    outputPerMinuteExact?: ExactNumber;
	    outputPerMachinePerMinute: number;
	    outputPerMachinePerMinuteExact?: ExactNumber;
	    cyclesPerMinute: number;
	    cyclesPerMinuteExact?: ExactNumber;
	    inputs: ItemRate[];
	    outputs: ItemRate[];
	    grossInputs: ItemRate[];
	    grossOutputs: ItemRate[];
	    utilization: number;
	    utilizationExact?: ExactNumber;
	    powerMw: number;
	    powerMwExact?: ExactNumber;
	
	    static createFrom(source: any = {}) {
	        return new ProductionCapacity(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.basis = source["basis"];
	        this.outputPerMinute = source["outputPerMinute"];
	        this.outputPerMinuteExact = this.convertValues(source["outputPerMinuteExact"], ExactNumber);
	        this.outputPerMachinePerMinute = source["outputPerMachinePerMinute"];
	        this.outputPerMachinePerMinuteExact = this.convertValues(source["outputPerMachinePerMinuteExact"], ExactNumber);
	        this.cyclesPerMinute = source["cyclesPerMinute"];
	        this.cyclesPerMinuteExact = this.convertValues(source["cyclesPerMinuteExact"], ExactNumber);
	        this.inputs = this.convertValues(source["inputs"], ItemRate);
	        this.outputs = this.convertValues(source["outputs"], ItemRate);
	        this.grossInputs = this.convertValues(source["grossInputs"], ItemRate);
	        this.grossOutputs = this.convertValues(source["grossOutputs"], ItemRate);
	        this.utilization = source["utilization"];
	        this.utilizationExact = this.convertValues(source["utilizationExact"], ExactNumber);
	        this.powerMw = source["powerMw"];
	        this.powerMwExact = this.convertValues(source["powerMwExact"], ExactNumber);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Production {
	    proliferatorMode: number;
	    recipeId: number;
	    machineCount: number;
	    exactMachineCount: number;
	    exactMachineCountExact?: ExactNumber;
	    roundingMargin: number;
	    roundingMarginExact?: ExactNumber;
	    runsPerMinuteExact?: ExactNumber;
	    machineType: number;
	    machineLv: number;
	    beltLv: number;
	    machineId: number;
	    outputCount: number;
	    outputExact?: ExactNumber;
	    mainItemId: number;
	    productionMode: number;
	    increaseLv: number;
	    increasePoints: number;
	    inputs: ItemRate[];
	    outputs: ItemRate[];
	    powerMw: number;
	    powerMwExact?: ExactNumber;
	    capacity?: ProductionCapacity;
	    targetItemIds: number[];
	
	    static createFrom(source: any = {}) {
	        return new Production(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.proliferatorMode = source["proliferatorMode"];
	        this.recipeId = source["recipeId"];
	        this.machineCount = source["machineCount"];
	        this.exactMachineCount = source["exactMachineCount"];
	        this.exactMachineCountExact = this.convertValues(source["exactMachineCountExact"], ExactNumber);
	        this.roundingMargin = source["roundingMargin"];
	        this.roundingMarginExact = this.convertValues(source["roundingMarginExact"], ExactNumber);
	        this.runsPerMinuteExact = this.convertValues(source["runsPerMinuteExact"], ExactNumber);
	        this.machineType = source["machineType"];
	        this.machineLv = source["machineLv"];
	        this.beltLv = source["beltLv"];
	        this.machineId = source["machineId"];
	        this.outputCount = source["outputCount"];
	        this.outputExact = this.convertValues(source["outputExact"], ExactNumber);
	        this.mainItemId = source["mainItemId"];
	        this.productionMode = source["productionMode"];
	        this.increaseLv = source["increaseLv"];
	        this.increasePoints = source["increasePoints"];
	        this.inputs = this.convertValues(source["inputs"], ItemRate);
	        this.outputs = this.convertValues(source["outputs"], ItemRate);
	        this.powerMw = source["powerMw"];
	        this.powerMwExact = this.convertValues(source["powerMwExact"], ExactNumber);
	        this.capacity = this.convertValues(source["capacity"], ProductionCapacity);
	        this.targetItemIds = source["targetItemIds"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Recipe {
	    id: number;
	    name: string;
	    type: number;
	    factories: number[];
	    items: number[];
	    itemCounts: number[];
	    results: number[];
	    resultCounts: number[];
	    timeSpend: number;
	    proliferator: number;
	
	    static createFrom(source: any = {}) {
	        return new Recipe(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.type = source["type"];
	        this.factories = source["factories"];
	        this.items = source["items"];
	        this.itemCounts = source["itemCounts"];
	        this.results = source["results"];
	        this.resultCounts = source["resultCounts"];
	        this.timeSpend = source["timeSpend"];
	        this.proliferator = source["proliferator"];
	    }
	}
	export class RecipeExtension {
	    recipeId: number;
	    mainItemId: number;
	    consumeItemId?: number;
	    role?: string;
	    deliverProduct?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RecipeExtension(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recipeId = source["recipeId"];
	        this.mainItemId = source["mainItemId"];
	        this.consumeItemId = source["consumeItemId"];
	        this.role = source["role"];
	        this.deliverProduct = source["deliverProduct"];
	    }
	}
	export class RecipeScheme {
	    building: number;
	    increasePoints: number;
	    productionMode: number;
	
	    static createFrom(source: any = {}) {
	        return new RecipeScheme(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.building = source["building"];
	        this.increasePoints = source["increasePoints"];
	        this.productionMode = source["productionMode"];
	    }
	}
	export class Settings {
	    miningSpeedOil?: number;
	    miningSpeedHydrogen?: number;
	    miningSpeedDeuterium?: number;
	    miningSpeedGasHydrate?: number;
	    coveredVeinsSmall?: number;
	    coveredVeinsLarge?: number;
	    miningEfficiencyLarge?: number;
	    miningSpeedMultiple?: number;
	    enemyDropMultiple?: number;
	    icarusManufacturingSpeed?: number;
	    fractionatingSpeed?: number;
	    fixedNum?: number;
	    stackResearchLab?: number;
	    proliferateItself?: boolean;
	    accRate?: number;
	    incRate?: number;
	    mineralizeList?: Record<string, boolean>;
	    naturalProductionLine?: NaturalProduction[];
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.miningSpeedOil = source["miningSpeedOil"];
	        this.miningSpeedHydrogen = source["miningSpeedHydrogen"];
	        this.miningSpeedDeuterium = source["miningSpeedDeuterium"];
	        this.miningSpeedGasHydrate = source["miningSpeedGasHydrate"];
	        this.coveredVeinsSmall = source["coveredVeinsSmall"];
	        this.coveredVeinsLarge = source["coveredVeinsLarge"];
	        this.miningEfficiencyLarge = source["miningEfficiencyLarge"];
	        this.miningSpeedMultiple = source["miningSpeedMultiple"];
	        this.enemyDropMultiple = source["enemyDropMultiple"];
	        this.icarusManufacturingSpeed = source["icarusManufacturingSpeed"];
	        this.fractionatingSpeed = source["fractionatingSpeed"];
	        this.fixedNum = source["fixedNum"];
	        this.stackResearchLab = source["stackResearchLab"];
	        this.proliferateItself = source["proliferateItself"];
	        this.accRate = source["accRate"];
	        this.incRate = source["incRate"];
	        this.mineralizeList = source["mineralizeList"];
	        this.naturalProductionLine = this.convertValues(source["naturalProductionLine"], NaturalProduction);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Scheme {
	    itemRecipeChoices?: Record<string, number>;
	    schemeForRecipe?: RecipeScheme[];
	    costWeight: CostWeight;
	
	    static createFrom(source: any = {}) {
	        return new Scheme(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemRecipeChoices = source["itemRecipeChoices"];
	        this.schemeForRecipe = this.convertValues(source["schemeForRecipe"], RecipeScheme);
	        this.costWeight = this.convertValues(source["costWeight"], CostWeight);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Target {
	    itemId: number;
	    ratePerMinute: number;
	    rateExact?: string;
	    exact?: ExactNumber;
	
	    static createFrom(source: any = {}) {
	        return new Target(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.rateExact = source["rateExact"];
	        this.exact = this.convertValues(source["exact"], ExactNumber);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Request {
	    targets: Target[];
	    dataset: string;
	    scheme: Scheme;
	    settings: Settings;
	    fixedSupplies?: FixedSupply[];
	    pinnedRecipes?: PinnedRecipe[];
	    extensions?: RecipeExtension[];
	    deliverItemIds?: number[];
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targets = this.convertValues(source["targets"], Target);
	        this.dataset = source["dataset"];
	        this.scheme = this.convertValues(source["scheme"], Scheme);
	        this.settings = this.convertValues(source["settings"], Settings);
	        this.fixedSupplies = this.convertValues(source["fixedSupplies"], FixedSupply);
	        this.pinnedRecipes = this.convertValues(source["pinnedRecipes"], PinnedRecipe);
	        this.extensions = this.convertValues(source["extensions"], RecipeExtension);
	        this.deliverItemIds = source["deliverItemIds"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Result {
	    statistics?: statistics.Report;
	    targets: Target[];
	    derivedTargetItemIds: number[];
	    deliverItemIds?: number[];
	    derivedTargets: DerivedTarget[];
	    dataset: string;
	    dataVersion: string;
	    gameVersion: string;
	    planId: string;
	    productions: Production[];
	    rawInputs: ItemRate[];
	    externalInputItemIds: number[];
	    flowGraph?: FlowGraph;
	    leftovers: ItemRate[];
	    byproducts: ByproductBalance[];
	    powerMw: number;
	    powerMwExact?: ExactNumber;
	    machineCount: number;
	    lpCost: number;
	    lpCostExact?: ExactNumber;
	    keyItems: number[];
	    warnings: string[];
	    amounts: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.statistics = this.convertValues(source["statistics"], statistics.Report);
	        this.targets = this.convertValues(source["targets"], Target);
	        this.derivedTargetItemIds = source["derivedTargetItemIds"];
	        this.deliverItemIds = source["deliverItemIds"];
	        this.derivedTargets = this.convertValues(source["derivedTargets"], DerivedTarget);
	        this.dataset = source["dataset"];
	        this.dataVersion = source["dataVersion"];
	        this.gameVersion = source["gameVersion"];
	        this.planId = source["planId"];
	        this.productions = this.convertValues(source["productions"], Production);
	        this.rawInputs = this.convertValues(source["rawInputs"], ItemRate);
	        this.externalInputItemIds = source["externalInputItemIds"];
	        this.flowGraph = this.convertValues(source["flowGraph"], FlowGraph);
	        this.leftovers = this.convertValues(source["leftovers"], ItemRate);
	        this.byproducts = this.convertValues(source["byproducts"], ByproductBalance);
	        this.powerMw = source["powerMw"];
	        this.powerMwExact = this.convertValues(source["powerMwExact"], ExactNumber);
	        this.machineCount = source["machineCount"];
	        this.lpCost = source["lpCost"];
	        this.lpCostExact = this.convertValues(source["lpCostExact"], ExactNumber);
	        this.keyItems = source["keyItems"];
	        this.warnings = source["warnings"];
	        this.amounts = source["amounts"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	

}

export namespace r2modman {
	
	export class Mod {
	    name: string;
	    displayName: string;
	    author: string;
	    version: string;
	    description: string;
	    websiteUrl: string;
	    dependencies: string[];
	    enabled: boolean;
	    canManage: boolean;
	    canDisable: boolean;
	    disableWith: string[];
	    disableReason: string;
	    canRemove: boolean;
	    removeReason: string;
	    warning: string;
	
	    static createFrom(source: any = {}) {
	        return new Mod(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.displayName = source["displayName"];
	        this.author = source["author"];
	        this.version = source["version"];
	        this.description = source["description"];
	        this.websiteUrl = source["websiteUrl"];
	        this.dependencies = source["dependencies"];
	        this.enabled = source["enabled"];
	        this.canManage = source["canManage"];
	        this.canDisable = source["canDisable"];
	        this.disableWith = source["disableWith"];
	        this.disableReason = source["disableReason"];
	        this.canRemove = source["canRemove"];
	        this.removeReason = source["removeReason"];
	        this.warning = source["warning"];
	    }
	}
	export class Profile {
	    name: string;
	    path: string;
	    modCount: number;
	    enabledCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Profile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.modCount = source["modCount"];
	        this.enabledCount = source["enabledCount"];
	    }
	}
	export class ProfileState {
	    profile?: Profile;
	    mods: Mod[];
	
	    static createFrom(source: any = {}) {
	        return new ProfileState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.profile = this.convertValues(source["profile"], Profile);
	        this.mods = this.convertValues(source["mods"], Mod);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace server {
	
	export class ProbeResult {
	    ok: boolean;
	    latencyMs: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ProbeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.latencyMs = source["latencyMs"];
	        this.message = source["message"];
	    }
	}

}

export namespace sphereblueprint {
	
	export class Orbit {
	    id: number;
	    radius: number;
	    rotation: number[];
	    enabled: boolean;
	    visible: boolean;
	    hsva: number[];
	
	    static createFrom(source: any = {}) {
	        return new Orbit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.radius = source["radius"];
	        this.rotation = source["rotation"];
	        this.enabled = source["enabled"];
	        this.visible = source["visible"];
	        this.hsva = source["hsva"];
	    }
	}
	export class Shell {
	    id: number;
	    nodes: number[];
	    seed: number;
	    color: number;
	    proto: number;
	
	    static createFrom(source: any = {}) {
	        return new Shell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.nodes = source["nodes"];
	        this.seed = source["seed"];
	        this.color = source["color"];
	        this.proto = source["proto"];
	    }
	}
	export class Frame {
	    id: number;
	    a: number;
	    b: number;
	    euler: boolean;
	    color: number;
	    proto: number;
	
	    static createFrom(source: any = {}) {
	        return new Frame(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.a = source["a"];
	        this.b = source["b"];
	        this.euler = source["euler"];
	        this.color = source["color"];
	        this.proto = source["proto"];
	    }
	}
	export class Node {
	    id: number;
	    pos: number[];
	    color: number;
	    proto: number;
	
	    static createFrom(source: any = {}) {
	        return new Node(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.pos = source["pos"];
	        this.color = source["color"];
	        this.proto = source["proto"];
	    }
	}
	export class Layer {
	    id: number;
	    radius: number;
	    rotation: number[];
	    visible: boolean;
	    nodes: Node[];
	    frames: Frame[];
	    shells: Shell[];
	    gridMode: number;
	    cellColors: string;
	
	    static createFrom(source: any = {}) {
	        return new Layer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.radius = source["radius"];
	        this.rotation = source["rotation"];
	        this.visible = source["visible"];
	        this.nodes = this.convertValues(source["nodes"], Node);
	        this.frames = this.convertValues(source["frames"], Frame);
	        this.shells = this.convertValues(source["shells"], Shell);
	        this.gridMode = source["gridMode"];
	        this.cellColors = source["cellColors"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Blueprint {
	    type: number;
	    gameVersion: string;
	    layers: Layer[];
	    orbits: Orbit[];
	
	    static createFrom(source: any = {}) {
	        return new Blueprint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.gameVersion = source["gameVersion"];
	        this.layers = this.convertValues(source["layers"], Layer);
	        this.orbits = this.convertValues(source["orbits"], Orbit);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	

}

export namespace sponsor {
	
	export class AcknowledgmentSponsor {
	    displayName: string;
	    avatar?: string;
	    anonymous: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new AcknowledgmentSponsor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.displayName = source["displayName"];
	        this.avatar = source["avatar"];
	        this.anonymous = source["anonymous"];
	        this.message = source["message"];
	    }
	}
	export class AcknowledgmentTierGroup {
	    level: number;
	    code: string;
	    name: string;
	    minAmountCents: number;
	    totalSponsors: number;
	    sponsors: AcknowledgmentSponsor[];
	
	    static createFrom(source: any = {}) {
	        return new AcknowledgmentTierGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.code = source["code"];
	        this.name = source["name"];
	        this.minAmountCents = source["minAmountCents"];
	        this.totalSponsors = source["totalSponsors"];
	        this.sponsors = this.convertValues(source["sponsors"], AcknowledgmentSponsor);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AcknowledgmentsRequest {
	    page?: number;
	    pageSize?: number;
	
	    static createFrom(source: any = {}) {
	        return new AcknowledgmentsRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	}
	export class AcknowledgmentsResult {
	    page: number;
	    pageSize: number;
	    total: number;
	    list: AcknowledgmentTierGroup[];
	    asOf: string;
	
	    static createFrom(source: any = {}) {
	        return new AcknowledgmentsResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.total = source["total"];
	        this.list = this.convertValues(source["list"], AcknowledgmentTierGroup);
	        this.asOf = source["asOf"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Binding {
	    bound: boolean;
	    provider: string;
	    afdianUserId: string;
	    afdianName: string;
	    boundAt?: string;
	    canUnbind: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Binding(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bound = source["bound"];
	        this.provider = source["provider"];
	        this.afdianUserId = source["afdianUserId"];
	        this.afdianName = source["afdianName"];
	        this.boundAt = source["boundAt"];
	        this.canUnbind = source["canUnbind"];
	    }
	}
	export class CatalogLevel {
	    level: number;
	    code: string;
	    name: string;
	    description: string;
	    minAmountCents: number;
	    hasPlanId: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CatalogLevel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.code = source["code"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.minAmountCents = source["minAmountCents"];
	        this.hasPlanId = source["hasPlanId"];
	    }
	}
	export class CatalogResult {
	    levels: CatalogLevel[];
	
	    static createFrom(source: any = {}) {
	        return new CatalogResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.levels = this.convertValues(source["levels"], CatalogLevel);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CheckoutRequest {
	    sessionKey: string;
	    level?: number;
	    planId?: string;
	
	    static createFrom(source: any = {}) {
	        return new CheckoutRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.level = source["level"];
	        this.planId = source["planId"];
	    }
	}
	export class CheckoutResult {
	    checkoutUrl: string;
	    customOrderId: string;
	    expireAt: string;
	
	    static createFrom(source: any = {}) {
	        return new CheckoutResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.checkoutUrl = source["checkoutUrl"];
	        this.customOrderId = source["customOrderId"];
	        this.expireAt = source["expireAt"];
	    }
	}
	export class ClaimRequest {
	    sessionKey: string;
	    outTradeNo: string;
	
	    static createFrom(source: any = {}) {
	        return new ClaimRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.outTradeNo = source["outTradeNo"];
	    }
	}
	export class Membership {
	    state: string;
	    isActive: boolean;
	    isPermanent: boolean;
	    level: number;
	    levelCode: string;
	    levelName: string;
	    accumulatedCents: number;
	    thresholdCents: number;
	    nextLevelCents?: number;
	    remainingCents: number;
	    entitlements: string[];
	    unlockedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new Membership(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.state = source["state"];
	        this.isActive = source["isActive"];
	        this.isPermanent = source["isPermanent"];
	        this.level = source["level"];
	        this.levelCode = source["levelCode"];
	        this.levelName = source["levelName"];
	        this.accumulatedCents = source["accumulatedCents"];
	        this.thresholdCents = source["thresholdCents"];
	        this.nextLevelCents = source["nextLevelCents"];
	        this.remainingCents = source["remainingCents"];
	        this.entitlements = source["entitlements"];
	        this.unlockedAt = source["unlockedAt"];
	    }
	}
	export class MyAcknowledgmentRequest {
	    sessionKey: string;
	
	    static createFrom(source: any = {}) {
	        return new MyAcknowledgmentRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	    }
	}
	export class MyAcknowledgmentResult {
	    eligible: boolean;
	    canSetMessage: boolean;
	    listed: boolean;
	    visibility: string;
	    displayName: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new MyAcknowledgmentResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.eligible = source["eligible"];
	        this.canSetMessage = source["canSetMessage"];
	        this.listed = source["listed"];
	        this.visibility = source["visibility"];
	        this.displayName = source["displayName"];
	        this.message = source["message"];
	    }
	}
	export class PublicLevel {
	    level: number;
	    code: string;
	    name: string;
	    description: string;
	    minAmountCents: number;
	    planId: string;
	    hasPlanId: boolean;
	    entitlements: string[];
	
	    static createFrom(source: any = {}) {
	        return new PublicLevel(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.code = source["code"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.minAmountCents = source["minAmountCents"];
	        this.planId = source["planId"];
	        this.hasPlanId = source["hasPlanId"];
	        this.entitlements = source["entitlements"];
	    }
	}
	export class UpdateMyAcknowledgmentRequest {
	    sessionKey: string;
	    visibility: string;
	    displayName?: string;
	    message?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateMyAcknowledgmentRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	        this.visibility = source["visibility"];
	        this.displayName = source["displayName"];
	        this.message = source["message"];
	    }
	}
	export class VerificationResult {
	    userId: number;
	    binding: Binding;
	    membership: Membership;
	    levels: PublicLevel[];
	
	    static createFrom(source: any = {}) {
	        return new VerificationResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.userId = source["userId"];
	        this.binding = this.convertValues(source["binding"], Binding);
	        this.membership = this.convertValues(source["membership"], Membership);
	        this.levels = this.convertValues(source["levels"], PublicLevel);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class VerifyRequest {
	    sessionKey: string;
	
	    static createFrom(source: any = {}) {
	        return new VerifyRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionKey = source["sessionKey"];
	    }
	}

}

export namespace statistics {
	
	export class Thermal {
	    inputPotentialMw: number;
	    inputPotentialMwExact?: exact.Rational;
	    outputPotentialMw: number;
	    outputPotentialMwExact?: exact.Rational;
	    ratedGenerationMw: number;
	    ratedGenerationMwExact?: exact.Rational;
	    ratedFuelUseMw: number;
	    ratedFuelUseMwExact?: exact.Rational;
	    dissipationMw?: number;
	
	    static createFrom(source: any = {}) {
	        return new Thermal(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inputPotentialMw = source["inputPotentialMw"];
	        this.inputPotentialMwExact = this.convertValues(source["inputPotentialMwExact"], exact.Rational);
	        this.outputPotentialMw = source["outputPotentialMw"];
	        this.outputPotentialMwExact = this.convertValues(source["outputPotentialMwExact"], exact.Rational);
	        this.ratedGenerationMw = source["ratedGenerationMw"];
	        this.ratedGenerationMwExact = this.convertValues(source["ratedGenerationMwExact"], exact.Rational);
	        this.ratedFuelUseMw = source["ratedFuelUseMw"];
	        this.ratedFuelUseMwExact = this.convertValues(source["ratedFuelUseMwExact"], exact.Rational);
	        this.dissipationMw = source["dissipationMw"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Power {
	    idleMw: number;
	    idleMwExact?: exact.Rational;
	    baseWorkMw: number;
	    baseWorkMwExact?: exact.Rational;
	    configuredWorkMw: number;
	    configuredWorkMwExact?: exact.Rational;
	    knownExpectedMw: number;
	    knownExpectedMwExact?: exact.Rational;
	    expectedMw?: number;
	    expectedMwExact?: exact.Rational;
	    unknownCount: number;
	    missingCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Power(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.idleMw = source["idleMw"];
	        this.idleMwExact = this.convertValues(source["idleMwExact"], exact.Rational);
	        this.baseWorkMw = source["baseWorkMw"];
	        this.baseWorkMwExact = this.convertValues(source["baseWorkMwExact"], exact.Rational);
	        this.configuredWorkMw = source["configuredWorkMw"];
	        this.configuredWorkMwExact = this.convertValues(source["configuredWorkMwExact"], exact.Rational);
	        this.knownExpectedMw = source["knownExpectedMw"];
	        this.knownExpectedMwExact = this.convertValues(source["knownExpectedMwExact"], exact.Rational);
	        this.expectedMw = source["expectedMw"];
	        this.expectedMwExact = this.convertValues(source["expectedMwExact"], exact.Rational);
	        this.unknownCount = source["unknownCount"];
	        this.missingCount = source["missingCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Rate {
	    itemId: number;
	    name: string;
	    ratePerMinute: number;
	    exact?: exact.Rational;
	
	    static createFrom(source: any = {}) {
	        return new Rate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.ratePerMinute = source["ratePerMinute"];
	        this.exact = this.convertValues(source["exact"], exact.Rational);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class BuildingGroup {
	    itemId: number;
	    name: string;
	    category: string;
	    count: number;
	    inputs: Rate[];
	    outputs: Rate[];
	    configuredInputs: Rate[];
	    configuredOutputs: Rate[];
	    power: Power;
	    thermal: Thermal;
	    utilization?: number;
	    utilizationExact?: exact.Rational;
	
	    static createFrom(source: any = {}) {
	        return new BuildingGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.count = source["count"];
	        this.inputs = this.convertValues(source["inputs"], Rate);
	        this.outputs = this.convertValues(source["outputs"], Rate);
	        this.configuredInputs = this.convertValues(source["configuredInputs"], Rate);
	        this.configuredOutputs = this.convertValues(source["configuredOutputs"], Rate);
	        this.power = this.convertValues(source["power"], Power);
	        this.thermal = this.convertValues(source["thermal"], Thermal);
	        this.utilization = source["utilization"];
	        this.utilizationExact = this.convertValues(source["utilizationExact"], exact.Rational);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HeatmapEntry {
	    buildingIndex: number;
	    itemId: number;
	    productionIndex: number;
	    areaIndex: number;
	    x: number;
	    y: number;
	    z: number;
	    utilization?: number;
	    utilizationExact?: exact.Rational;
	    expectedMw?: number;
	    expectedMwExact?: exact.Rational;
	    configuredWorkMw: number;
	    configuredWorkMwExact?: exact.Rational;
	    thermal: Thermal;
	
	    static createFrom(source: any = {}) {
	        return new HeatmapEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.buildingIndex = source["buildingIndex"];
	        this.itemId = source["itemId"];
	        this.productionIndex = source["productionIndex"];
	        this.areaIndex = source["areaIndex"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	        this.utilization = source["utilization"];
	        this.utilizationExact = this.convertValues(source["utilizationExact"], exact.Rational);
	        this.expectedMw = source["expectedMw"];
	        this.expectedMwExact = this.convertValues(source["expectedMwExact"], exact.Rational);
	        this.configuredWorkMw = source["configuredWorkMw"];
	        this.configuredWorkMwExact = this.convertValues(source["configuredWorkMwExact"], exact.Rational);
	        this.thermal = this.convertValues(source["thermal"], Thermal);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Line {
	    productionIndex: number;
	    recipeId: number;
	    machineId: number;
	    machineName: string;
	    count: number;
	    exactCount: number;
	    exactCountExact?: exact.Rational;
	    utilization: number;
	    utilizationExact?: exact.Rational;
	    proliferatorMode: number;
	    points: number;
	    powerMultiplier: number;
	    powerMultiplierExact?: exact.Rational;
	    inputs: Rate[];
	    outputs: Rate[];
	    netInputs: Rate[];
	    netOutputs: Rate[];
	    configuredInputs: Rate[];
	    configuredOutputs: Rate[];
	    jointProducts: number[];
	    power: Power;
	    thermal: Thermal;
	
	    static createFrom(source: any = {}) {
	        return new Line(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.productionIndex = source["productionIndex"];
	        this.recipeId = source["recipeId"];
	        this.machineId = source["machineId"];
	        this.machineName = source["machineName"];
	        this.count = source["count"];
	        this.exactCount = source["exactCount"];
	        this.exactCountExact = this.convertValues(source["exactCountExact"], exact.Rational);
	        this.utilization = source["utilization"];
	        this.utilizationExact = this.convertValues(source["utilizationExact"], exact.Rational);
	        this.proliferatorMode = source["proliferatorMode"];
	        this.points = source["points"];
	        this.powerMultiplier = source["powerMultiplier"];
	        this.powerMultiplierExact = this.convertValues(source["powerMultiplierExact"], exact.Rational);
	        this.inputs = this.convertValues(source["inputs"], Rate);
	        this.outputs = this.convertValues(source["outputs"], Rate);
	        this.netInputs = this.convertValues(source["netInputs"], Rate);
	        this.netOutputs = this.convertValues(source["netOutputs"], Rate);
	        this.configuredInputs = this.convertValues(source["configuredInputs"], Rate);
	        this.configuredOutputs = this.convertValues(source["configuredOutputs"], Rate);
	        this.jointProducts = source["jointProducts"];
	        this.power = this.convertValues(source["power"], Power);
	        this.thermal = this.convertValues(source["thermal"], Thermal);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Material {
	    itemId: number;
	    name: string;
	    importedPerMinute: number;
	    importedPerMinuteExact?: exact.Rational;
	    producedPerMinute: number;
	    producedPerMinuteExact?: exact.Rational;
	    consumedPerMinute: number;
	    consumedPerMinuteExact?: exact.Rational;
	    targetPerMinute: number;
	    targetPerMinuteExact?: exact.Rational;
	    surplusPerMinute: number;
	    surplusPerMinuteExact?: exact.Rational;
	    grossInputPerMinute: number;
	    grossInputPerMinuteExact?: exact.Rational;
	    grossOutputPerMinute: number;
	    grossOutputPerMinuteExact?: exact.Rational;
	    localRecyclePerMinute: number;
	    localRecyclePerMinuteExact?: exact.Rational;
	    balanceResidualPerMinute: number;
	    balanceResidualPerMinuteExact?: exact.Rational;
	    jointProduct: boolean;
	    hasSurplus: boolean;
	    heatValueMj?: number;
	    heatValueMjExact?: exact.Rational;
	    importPotentialMw: number;
	    importPotentialMwExact?: exact.Rational;
	    exportPotentialMw: number;
	    exportPotentialMwExact?: exact.Rational;
	
	    static createFrom(source: any = {}) {
	        return new Material(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.itemId = source["itemId"];
	        this.name = source["name"];
	        this.importedPerMinute = source["importedPerMinute"];
	        this.importedPerMinuteExact = this.convertValues(source["importedPerMinuteExact"], exact.Rational);
	        this.producedPerMinute = source["producedPerMinute"];
	        this.producedPerMinuteExact = this.convertValues(source["producedPerMinuteExact"], exact.Rational);
	        this.consumedPerMinute = source["consumedPerMinute"];
	        this.consumedPerMinuteExact = this.convertValues(source["consumedPerMinuteExact"], exact.Rational);
	        this.targetPerMinute = source["targetPerMinute"];
	        this.targetPerMinuteExact = this.convertValues(source["targetPerMinuteExact"], exact.Rational);
	        this.surplusPerMinute = source["surplusPerMinute"];
	        this.surplusPerMinuteExact = this.convertValues(source["surplusPerMinuteExact"], exact.Rational);
	        this.grossInputPerMinute = source["grossInputPerMinute"];
	        this.grossInputPerMinuteExact = this.convertValues(source["grossInputPerMinuteExact"], exact.Rational);
	        this.grossOutputPerMinute = source["grossOutputPerMinute"];
	        this.grossOutputPerMinuteExact = this.convertValues(source["grossOutputPerMinuteExact"], exact.Rational);
	        this.localRecyclePerMinute = source["localRecyclePerMinute"];
	        this.localRecyclePerMinuteExact = this.convertValues(source["localRecyclePerMinuteExact"], exact.Rational);
	        this.balanceResidualPerMinute = source["balanceResidualPerMinute"];
	        this.balanceResidualPerMinuteExact = this.convertValues(source["balanceResidualPerMinuteExact"], exact.Rational);
	        this.jointProduct = source["jointProduct"];
	        this.hasSurplus = source["hasSurplus"];
	        this.heatValueMj = source["heatValueMj"];
	        this.heatValueMjExact = this.convertValues(source["heatValueMjExact"], exact.Rational);
	        this.importPotentialMw = source["importPotentialMw"];
	        this.importPotentialMwExact = this.convertValues(source["importPotentialMwExact"], exact.Rational);
	        this.exportPotentialMw = source["exportPotentialMw"];
	        this.exportPotentialMwExact = this.convertValues(source["exportPotentialMwExact"], exact.Rational);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Space {
	    buildingFootprintAreaGrid2: number;
	    envelopeAreaGrid2: number;
	    occupiedAreaGrid2: number;
	    utilization: number;
	    beltCount: number;
	    totalBeltLengthMeters: number;
	    areaCount: number;
	
	    static createFrom(source: any = {}) {
	        return new Space(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.buildingFootprintAreaGrid2 = source["buildingFootprintAreaGrid2"];
	        this.envelopeAreaGrid2 = source["envelopeAreaGrid2"];
	        this.occupiedAreaGrid2 = source["occupiedAreaGrid2"];
	        this.utilization = source["utilization"];
	        this.beltCount = source["beltCount"];
	        this.totalBeltLengthMeters = source["totalBeltLengthMeters"];
	        this.areaCount = source["areaCount"];
	    }
	}
	export class Report {
	    schemaVersion: string;
	    scope: string;
	    planId: string;
	    dataVersion: string;
	    gameVersion: string;
	    factsVersion: string;
	    buildingCount: number;
	    productionMachineCount: number;
	    productionLineCount: number;
	    buildings: BuildingGroup[];
	    lines: Line[];
	    materials: Material[];
	    power: Power;
	    thermal: Thermal;
	    hasSurplus: boolean;
	    surplusItemCount: number;
	    space?: Space;
	    heatmap: HeatmapEntry[];
	    notes: string[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemaVersion = source["schemaVersion"];
	        this.scope = source["scope"];
	        this.planId = source["planId"];
	        this.dataVersion = source["dataVersion"];
	        this.gameVersion = source["gameVersion"];
	        this.factsVersion = source["factsVersion"];
	        this.buildingCount = source["buildingCount"];
	        this.productionMachineCount = source["productionMachineCount"];
	        this.productionLineCount = source["productionLineCount"];
	        this.buildings = this.convertValues(source["buildings"], BuildingGroup);
	        this.lines = this.convertValues(source["lines"], Line);
	        this.materials = this.convertValues(source["materials"], Material);
	        this.power = this.convertValues(source["power"], Power);
	        this.thermal = this.convertValues(source["thermal"], Thermal);
	        this.hasSurplus = source["hasSurplus"];
	        this.surplusItemCount = source["surplusItemCount"];
	        this.space = this.convertValues(source["space"], Space);
	        this.heatmap = this.convertValues(source["heatmap"], HeatmapEntry);
	        this.notes = source["notes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace system {
	
	export class AccountBindEmailRequest {
	    email: string;
	    emailCode: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountBindEmailRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.email = source["email"];
	        this.emailCode = source["emailCode"];
	    }
	}
	export class AccountCaptcha {
	    captchaId: string;
	    picPath: string;
	    captchaLength: number;
	    openCaptcha: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AccountCaptcha(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.captchaId = source["captchaId"];
	        this.picPath = source["picPath"];
	        this.captchaLength = source["captchaLength"];
	        this.openCaptcha = source["openCaptcha"];
	    }
	}
	export class AccountChangePasswordRequest {
	    password: string;
	    newPassword: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountChangePasswordRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.password = source["password"];
	        this.newPassword = source["newPassword"];
	    }
	}
	export class AccountEmailCodeReceipt {
	    expiresInSeconds: number;
	    retryAfterSeconds: number;
	
	    static createFrom(source: any = {}) {
	        return new AccountEmailCodeReceipt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.expiresInSeconds = source["expiresInSeconds"];
	        this.retryAfterSeconds = source["retryAfterSeconds"];
	    }
	}
	export class AccountLoginRequest {
	    username: string;
	    password: string;
	    captcha?: string;
	    captchaId?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountLoginRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.username = source["username"];
	        this.password = source["password"];
	        this.captcha = source["captcha"];
	        this.captchaId = source["captchaId"];
	    }
	}
	export class AccountSessionState {
	    ready: boolean;
	    authenticated: boolean;
	    verified: boolean;
	    needChangePassword: boolean;
	    status: string;
	    subjectId: string;
	    generation: string;
	    serverKey: string;
	    user?: AccountUser;
	
	    static createFrom(source: any = {}) {
	        return new AccountSessionState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ready = source["ready"];
	        this.authenticated = source["authenticated"];
	        this.verified = source["verified"];
	        this.needChangePassword = source["needChangePassword"];
	        this.status = source["status"];
	        this.subjectId = source["subjectId"];
	        this.generation = source["generation"];
	        this.serverKey = source["serverKey"];
	        this.user = this.convertValues(source["user"], AccountUser);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AccountUser {
	    ID: number;
	    uuid: string;
	    userName: string;
	    nickName: string;
	    headerImg: string;
	    phone: string;
	    email: string;
	    verifiedEmail?: string;
	    authorityId: number;
	    enable: number;
	    originSetting: Record<string, any>;
	    passwordUpdatedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountUser(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ID = source["ID"];
	        this.uuid = source["uuid"];
	        this.userName = source["userName"];
	        this.nickName = source["nickName"];
	        this.headerImg = source["headerImg"];
	        this.phone = source["phone"];
	        this.email = source["email"];
	        this.verifiedEmail = source["verifiedEmail"];
	        this.authorityId = source["authorityId"];
	        this.enable = source["enable"];
	        this.originSetting = source["originSetting"];
	        this.passwordUpdatedAt = source["passwordUpdatedAt"];
	    }
	}
	export class AccountLoginResult {
	    user: AccountUser;
	    expiresAt: number;
	    needChangePassword: boolean;
	    session: AccountSessionState;
	
	    static createFrom(source: any = {}) {
	        return new AccountLoginResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.user = this.convertValues(source["user"], AccountUser);
	        this.expiresAt = source["expiresAt"];
	        this.needChangePassword = source["needChangePassword"];
	        this.session = this.convertValues(source["session"], AccountSessionState);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AccountRegisterRequest {
	    username: string;
	    password: string;
	    email: string;
	    emailCode: string;
	    nickName?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountRegisterRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.username = source["username"];
	        this.password = source["password"];
	        this.email = source["email"];
	        this.emailCode = source["emailCode"];
	        this.nickName = source["nickName"];
	    }
	}
	export class AccountResetPasswordRequest {
	    email: string;
	    emailCode: string;
	    newPassword: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountResetPasswordRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.email = source["email"];
	        this.emailCode = source["emailCode"];
	        this.newPassword = source["newPassword"];
	    }
	}
	export class AccountSelfInfoRequest {
	    nickName?: string;
	    headerImg?: string;
	    phone?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountSelfInfoRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nickName = source["nickName"];
	        this.headerImg = source["headerImg"];
	        this.phone = source["phone"];
	    }
	}
	export class AccountSendBindEmailCodeRequest {
	    email: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountSendBindEmailCodeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.email = source["email"];
	    }
	}
	export class AccountSendEmailCodeRequest {
	    purpose: string;
	    email: string;
	    captchaId: string;
	    captcha: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountSendEmailCodeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.purpose = source["purpose"];
	        this.email = source["email"];
	        this.captchaId = source["captchaId"];
	        this.captcha = source["captcha"];
	    }
	}
	export class AccountSessionSnapshot {
	    session: AccountSessionState;
	    message?: string;
	
	    static createFrom(source: any = {}) {
	        return new AccountSessionSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.session = this.convertValues(source["session"], AccountSessionState);
	        this.message = source["message"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class ClientNoticeHistoryEntry {
	    id: string;
	    revision: number;
	    kind: string;
	    title: string;
	    contentFormat: string;
	    content: string;
	    publishedAt: string;
	    startsAt?: string;
	    endsAt?: string;
	    state: string;
	    read: boolean;
	    readAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new ClientNoticeHistoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.revision = source["revision"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.contentFormat = source["contentFormat"];
	        this.content = source["content"];
	        this.publishedAt = source["publishedAt"];
	        this.startsAt = source["startsAt"];
	        this.endsAt = source["endsAt"];
	        this.state = source["state"];
	        this.read = source["read"];
	        this.readAt = source["readAt"];
	    }
	}
	export class ClientNoticeItem {
	    id: string;
	    revision: number;
	    kind: string;
	    title: string;
	    contentFormat: string;
	    content: string;
	    publishedAt: string;
	    startsAt?: string;
	    endsAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new ClientNoticeItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.revision = source["revision"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.contentFormat = source["contentFormat"];
	        this.content = source["content"];
	        this.publishedAt = source["publishedAt"];
	        this.startsAt = source["startsAt"];
	        this.endsAt = source["endsAt"];
	    }
	}
	export class ClientNoticeMarkReadReceipt {
	    subjectId: string;
	    id: string;
	    revision: number;
	    firstReadAt: string;
	
	    static createFrom(source: any = {}) {
	        return new ClientNoticeMarkReadReceipt(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.subjectId = source["subjectId"];
	        this.id = source["id"];
	        this.revision = source["revision"];
	        this.firstReadAt = source["firstReadAt"];
	    }
	}
	export class ConfigUnitInfo {
	    name: string;
	    group: string;
	    key: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigUnitInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.group = source["group"];
	        this.key = source["key"];
	    }
	}
	export class LogHealth {
	    file: diagnostics.Health;
	    indexError: string;
	    pending: number;
	
	    static createFrom(source: any = {}) {
	        return new LogHealth(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = this.convertValues(source["file"], diagnostics.Health);
	        this.indexError = source["indexError"];
	        this.pending = source["pending"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LogListResult {
	    items: logging.Entry[];
	    total: number;
	    page: number;
	    pageSize: number;
	    warning: string;
	
	    static createFrom(source: any = {}) {
	        return new LogListResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], logging.Entry);
	        this.total = source["total"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	        this.warning = source["warning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LogQuery {
	    namespaces: string[];
	    levels: string[];
	    handlers: string[];
	    namespace: string;
	    level: string;
	    source: string;
	    handler: string;
	    keyword: string;
	    sessionId: string;
	    operationId: string;
	    from: string;
	    to: string;
	    page: number;
	    pageSize: number;
	
	    static createFrom(source: any = {}) {
	        return new LogQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.namespaces = source["namespaces"];
	        this.levels = source["levels"];
	        this.handlers = source["handlers"];
	        this.namespace = source["namespace"];
	        this.level = source["level"];
	        this.source = source["source"];
	        this.handler = source["handler"];
	        this.keyword = source["keyword"];
	        this.sessionId = source["sessionId"];
	        this.operationId = source["operationId"];
	        this.from = source["from"];
	        this.to = source["to"];
	        this.page = source["page"];
	        this.pageSize = source["pageSize"];
	    }
	}
	export class NotificationReadResult {
	    affected: number;
	
	    static createFrom(source: any = {}) {
	        return new NotificationReadResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.affected = source["affected"];
	    }
	}
	export class NotificationUnread {
	    total: number;
	    categories: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new NotificationUnread(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.total = source["total"];
	        this.categories = source["categories"];
	    }
	}
	export class TutorialProgressDTO {
	    pageKey: string;
	    tutorialVersion: number;
	    status: string;
	    completed: boolean;
	    skipped: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TutorialProgressDTO(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pageKey = source["pageKey"];
	        this.tutorialVersion = source["tutorialVersion"];
	        this.status = source["status"];
	        this.completed = source["completed"];
	        this.skipped = source["skipped"];
	    }
	}

}

export namespace updater {
	
	export class CheckResult {
	    channel: string;
	    releaseId: string;
	    currentVersion: string;
	    latestVersion: string;
	    hasUpdate: boolean;
	    assetName: string;
	    assetUrl: string;
	    releaseName: string;
	    releaseNotes: string;
	    releaseUrl: string;
	    publishedAt: string;
	    os: string;
	    arch: string;
	
	    static createFrom(source: any = {}) {
	        return new CheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.channel = source["channel"];
	        this.releaseId = source["releaseId"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.hasUpdate = source["hasUpdate"];
	        this.assetName = source["assetName"];
	        this.assetUrl = source["assetUrl"];
	        this.releaseName = source["releaseName"];
	        this.releaseNotes = source["releaseNotes"];
	        this.releaseUrl = source["releaseUrl"];
	        this.publishedAt = source["publishedAt"];
	        this.os = source["os"];
	        this.arch = source["arch"];
	    }
	}
	export class UpdateResult {
	    prepared: boolean;
	    targetVersion: string;
	    message: string;
	    check: CheckResult;
	
	    static createFrom(source: any = {}) {
	        return new UpdateResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.prepared = source["prepared"];
	        this.targetVersion = source["targetVersion"];
	        this.message = source["message"];
	        this.check = this.convertValues(source["check"], CheckResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace updates {
	
	export class PackageUpdate {
	    packageKey: string;
	    currentVersion: string;
	    latestVersion: string;
	    latestPackage: modDependence.RemoteModPackageDTO;
	
	    static createFrom(source: any = {}) {
	        return new PackageUpdate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.packageKey = source["packageKey"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.latestPackage = this.convertValues(source["latestPackage"], modDependence.RemoteModPackageDTO);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace workflowjournal {
	
	export class NodeDescription {
	    source: string;
	    schemaID?: string;
	    control?: Record<string, any>;
	    path: string;
	    parentPath?: string;
	    id: string;
	    type: string;
	    relation: string;
	    tool?: string;
	    call?: string;
	    children?: string[];
	    parameters?: Record<string, any>;
	    parameterSchema?: Record<string, any>;
	    parameterSources?: Record<string, string>;
	    parametersTruncated?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new NodeDescription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.schemaID = source["schemaID"];
	        this.control = source["control"];
	        this.path = source["path"];
	        this.parentPath = source["parentPath"];
	        this.id = source["id"];
	        this.type = source["type"];
	        this.relation = source["relation"];
	        this.tool = source["tool"];
	        this.call = source["call"];
	        this.children = source["children"];
	        this.parameters = source["parameters"];
	        this.parameterSchema = source["parameterSchema"];
	        this.parameterSources = source["parameterSources"];
	        this.parametersTruncated = source["parametersTruncated"];
	    }
	}
	export class ToolDescription {
	    schemaTruncated?: boolean;
	    id: string;
	    implementation?: string;
	    traceFields?: string[];
	    parameterSchema?: Record<string, any>;
	
	    static createFrom(source: any = {}) {
	        return new ToolDescription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schemaTruncated = source["schemaTruncated"];
	        this.id = source["id"];
	        this.implementation = source["implementation"];
	        this.traceFields = source["traceFields"];
	        this.parameterSchema = source["parameterSchema"];
	    }
	}
	export class PlanDescription {
	    tools?: ToolDescription[];
	    id: string;
	    fingerprint: string;
	    nodes: NodeDescription[];
	
	    static createFrom(source: any = {}) {
	        return new PlanDescription(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tools = this.convertValues(source["tools"], ToolDescription);
	        this.id = source["id"];
	        this.fingerprint = source["fingerprint"];
	        this.nodes = this.convertValues(source["nodes"], NodeDescription);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Description {
	    code: string;
	    message: string;
	    graph?: PlanDescription;
	
	    static createFrom(source: any = {}) {
	        return new Description(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.graph = this.convertValues(source["graph"], PlanDescription);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ExecutionEvent {
	    sequence: number;
	    timestamp: string;
	    fingerprint: string;
	    instanceID: string;
	    path: string;
	    definitionPath: string;
	    parentPath?: string;
	    type: string;
	    status: string;
	    tool?: string;
	    candidate: number;
	    region?: string;
	    revisionBefore: number;
	    revisionAfter: number;
	    effectiveParameters?: Record<string, any>;
	    parameterSources?: Record<string, string>;
	    durationMs: number;
	    selection?: string;
	    failure?: string;
	    failureCode?: string;
	    parametersTruncated?: boolean;
	    eventsLost?: number;
	    diagnostics?: string[];
	    diagnosticsTruncated?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExecutionEvent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sequence = source["sequence"];
	        this.timestamp = source["timestamp"];
	        this.fingerprint = source["fingerprint"];
	        this.instanceID = source["instanceID"];
	        this.path = source["path"];
	        this.definitionPath = source["definitionPath"];
	        this.parentPath = source["parentPath"];
	        this.type = source["type"];
	        this.status = source["status"];
	        this.tool = source["tool"];
	        this.candidate = source["candidate"];
	        this.region = source["region"];
	        this.revisionBefore = source["revisionBefore"];
	        this.revisionAfter = source["revisionAfter"];
	        this.effectiveParameters = source["effectiveParameters"];
	        this.parameterSources = source["parameterSources"];
	        this.durationMs = source["durationMs"];
	        this.selection = source["selection"];
	        this.failure = source["failure"];
	        this.failureCode = source["failureCode"];
	        this.parametersTruncated = source["parametersTruncated"];
	        this.eventsLost = source["eventsLost"];
	        this.diagnostics = source["diagnostics"];
	        this.diagnosticsTruncated = source["diagnosticsTruncated"];
	    }
	}
	export class Event {
	    taskId: string;
	    sequence: number;
	    event: ExecutionEvent;
	
	    static createFrom(source: any = {}) {
	        return new Event(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.taskId = source["taskId"];
	        this.sequence = source["sequence"];
	        this.event = this.convertValues(source["event"], ExecutionEvent);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class Page {
	    code: string;
	    message: string;
	    taskId: string;
	    events: Event[];
	    next: number;
	    firstSequence: number;
	    lastSequence: number;
	    gap: boolean;
	    complete: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Page(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.taskId = source["taskId"];
	        this.events = this.convertValues(source["events"], Event);
	        this.next = source["next"];
	        this.firstSequence = source["firstSequence"];
	        this.lastSequence = source["lastSequence"];
	        this.gap = source["gap"];
	        this.complete = source["complete"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Snapshot {
	    code: string;
	    message: string;
	    taskId: string;
	    state: string;
	    fingerprint: string;
	    trackingAvailable: boolean;
	    trackingErrorCode?: string;
	    trackingErrorMessage?: string;
	    startedAt: string;
	    finishedAt: string;
	    firstSequence: number;
	    lastSequence: number;
	    droppedEvents: number;
	    lostEvents: number;
	    engineEventsLost: number;
	    eventCount: number;
	    retainedBytes: number;
	    errorCode?: string;
	    errorMessage?: string;
	    graph?: PlanDescription;
	
	    static createFrom(source: any = {}) {
	        return new Snapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.message = source["message"];
	        this.taskId = source["taskId"];
	        this.state = source["state"];
	        this.fingerprint = source["fingerprint"];
	        this.trackingAvailable = source["trackingAvailable"];
	        this.trackingErrorCode = source["trackingErrorCode"];
	        this.trackingErrorMessage = source["trackingErrorMessage"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.firstSequence = source["firstSequence"];
	        this.lastSequence = source["lastSequence"];
	        this.droppedEvents = source["droppedEvents"];
	        this.lostEvents = source["lostEvents"];
	        this.engineEventsLost = source["engineEventsLost"];
	        this.eventCount = source["eventCount"];
	        this.retainedBytes = source["retainedBytes"];
	        this.errorCode = source["errorCode"];
	        this.errorMessage = source["errorMessage"];
	        this.graph = this.convertValues(source["graph"], PlanDescription);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

