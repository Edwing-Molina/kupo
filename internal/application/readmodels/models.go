// Package readmodels define los modelos de lectura y contratos de consulta para el Portal del Cliente (RF11) y Resumen Administrativo (RF12).
package readmodels

import (
	"context"
	"time"
)

// StampCardView resume el progreso de sellos y ubicación visible de un negocio en el portal del cliente (RF11/RF23).
type StampCardView struct {
	BusinessID   string
	BusinessName string
	ActiveStamps int
	StampsGoal   int
	RewardType   string
	RewardTitle  string
	LogoURL      string
	BrandColor   string
	Address      string
	MapsURL      string
}

// CustomerCouponView representa un cupón personal o público visible para el cliente en RF11.
type CustomerCouponView struct {
	ID                string
	BusinessID        string
	BusinessName      string
	Code              string
	IsPersonal        bool
	DiscountType      string
	DiscountValue     int64
	Currency          string
	RewardTitle       string
	MinOrderAmount    int64
	MaxDiscountAmount *int64
	ExpiresAt         time.Time
}

// CustomerRedemptionView resume una redención histórica del cliente.
type CustomerRedemptionView struct {
	ID             string
	BusinessName   string
	CouponCode     string
	OrderAmount    int64
	DiscountAmount int64
	FinalAmount    int64
	Currency       string
	RedeemedAt     time.Time
}

// CustomerPortal agrupa toda la vista del Portal del Cliente (RF11).
type CustomerPortal struct {
	CustomerID  string
	Name        string
	Phone       string
	QRToken     string
	StampCards  []StampCardView
	Coupons     []CustomerCouponView
	Redemptions []CustomerRedemptionView
}

// CustomerPortalReader consulta el portal consolidado de un cliente autenticado (RF11).
type CustomerPortalReader interface {
	GetCustomerPortal(ctx context.Context, customerID string, nowUTC time.Time) (CustomerPortal, error)
}

// BusinessRedemptionItem representa una fila del historial administrativo de redenciones (RF12).
type BusinessRedemptionItem struct {
	ID             string
	CouponCode     string
	CustomerName   string
	CustomerPhone  string
	StaffName      string
	OrderAmount    int64
	DiscountAmount int64
	FinalAmount    int64
	Currency       string
	RedeemedAt     time.Time
}

// BusinessSummary resume métricas y redenciones paginadas de un negocio (RF12).
type BusinessSummary struct {
	TotalStampsGranted int
	TotalCoupons       int
	ActiveCoupons      int
	TotalRedemptions   int
	Redemptions        []BusinessRedemptionItem
	Limit              int
	Offset             int
	Total              int
}

// BusinessSummaryReader consulta el resumen e historial paginado del negocio autenticado (RF12).
type BusinessSummaryReader interface {
	GetBusinessSummary(ctx context.Context, businessID string, limit, offset int, couponCode string) (BusinessSummary, error)
}
