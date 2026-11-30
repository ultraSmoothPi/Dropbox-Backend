package dao

type ParcelBox struct {
	ParcelID *string `gorm:"column:parcel_id;type:uuid;primaryKey;index"`
	BoxID    *string `gorm:"column:box_id;type:uuid;primaryKey;index"`
}

func (ParcelBox) TableName() string { return "parcel_boxes" }
