package server

import (
	"github.com/zzaiyan/VisitorTrace/internal/geoip"
	"github.com/zzaiyan/VisitorTrace/internal/store"
)

// The database stores subdivision codes, not translated province names.
var chinaRegions = map[string][2]string{
	"AH": {"安徽省", "Anhui"}, "BJ": {"北京市", "Beijing"}, "CQ": {"重庆市", "Chongqing"}, "FJ": {"福建省", "Fujian"},
	"GD": {"广东省", "Guangdong"}, "GS": {"甘肃省", "Gansu"}, "GX": {"广西", "Guangxi"}, "GZ": {"贵州省", "Guizhou"},
	"HA": {"河南省", "Henan"}, "HB": {"湖北省", "Hubei"}, "HE": {"河北省", "Hebei"}, "HI": {"海南省", "Hainan"},
	"HL": {"黑龙江省", "Heilongjiang"}, "HN": {"湖南省", "Hunan"}, "JL": {"吉林省", "Jilin"}, "JS": {"江苏省", "Jiangsu"},
	"JX": {"江西省", "Jiangxi"}, "LN": {"辽宁省", "Liaoning"}, "NM": {"内蒙古", "Inner Mongolia"}, "NX": {"宁夏", "Ningxia"},
	"QH": {"青海省", "Qinghai"}, "SC": {"四川省", "Sichuan"}, "SD": {"山东省", "Shandong"}, "SH": {"上海市", "Shanghai"},
	"SN": {"陕西省", "Shaanxi"}, "SX": {"山西省", "Shanxi"}, "TJ": {"天津市", "Tianjin"}, "XJ": {"新疆", "Xinjiang"},
	"XZ": {"西藏", "Tibet"}, "YN": {"云南省", "Yunnan"}, "ZJ": {"浙江省", "Zhejiang"},
	"HK": {"香港", "Hong Kong"}, "MO": {"澳门", "Macao"}, "TW": {"台湾", "Taiwan"},
}

type recordPlace struct{ City, Region, Country string }

func cityDisplayName(lang, country, region, city string) string {
	if lang == "zh-CN" && country == "CN" {
		if name := geoip.ChineseCity(region, city); name != "" {
			return name
		}
	}
	return city
}

func recordLocation(lang string, r store.PageviewRecord) recordPlace {
	l := geoip.PostprocessLocation(geoip.Location{CountryCode: r.CountryCode, RegionCode: r.RegionCode, City: r.City})
	place := recordPlace{City: cityDisplayName(lang, l.CountryCode, l.RegionCode, l.City), Region: l.RegionCode, Country: l.CountryCode}
	// Some legacy rows have only a locality. Do not infer a country for them.
	if r.CountryCode == "" {
		return recordPlace{City: r.City, Region: r.RegionCode}
	}
	if l.CountryCode == "CN" {
		if names, ok := chinaRegions[l.RegionCode]; ok {
			place.Region = names[1]
			if lang == "zh-CN" {
				place.Region = names[0]
			}
		}
	}
	return place
}
