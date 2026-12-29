package menu

import (
	"context"
	"fmt"
	"strings"

	"github.com/tabletap/backend/internal/platform/audit"
	"github.com/tabletap/backend/internal/staff"
)

// Service enforces admin RBAC, validation, integer money bounds, and tenant isolation for menus.
type Service struct {
	repo  Repository
	audit audit.Recorder
}

// NewService constructs a menu Service.
func NewService(repo Repository, auditor audit.Recorder) *Service {
	return &Service{repo: repo, audit: auditor}
}

func (s *Service) ListAdminCategories(ctx context.Context, p staff.Principal) ([]Category, error) {
	if p.Role != staff.RoleAdmin {
		return nil, ErrForbidden
	}
	return s.repo.ListCategories(ctx, p.RestaurantID, false)
}

func (s *Service) CreateCategory(ctx context.Context, p staff.Principal, rawName string, displayOrder int, requestID string) (Category, error) {
	if p.Role != staff.RoleAdmin {
		return Category{}, ErrForbidden
	}
	name, err := SanitizeLabel(rawName, 100, "name")
	if err != nil {
		return Category{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	cat, err := s.repo.CreateCategory(ctx, p.RestaurantID, name, displayOrder)
	if err != nil {
		return Category{}, err
	}
	s.recordAudit(ctx, p, "menu.category_created", "menu_category", cat.ID, requestID, map[string]any{"name": cat.Name})
	return cat, nil
}

func (s *Service) UpdateCategory(ctx context.Context, p staff.Principal, categoryID string, rawName *string, displayOrder *int, isActive *bool, requestID string) (Category, error) {
	if p.Role != staff.RoleAdmin {
		return Category{}, ErrForbidden
	}
	var namePtr *string
	if rawName != nil {
		name, err := SanitizeLabel(*rawName, 100, "name")
		if err != nil {
			return Category{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
		namePtr = &name
	}
	cat, err := s.repo.UpdateCategory(ctx, p.RestaurantID, categoryID, namePtr, displayOrder, isActive)
	if err != nil {
		return Category{}, err
	}
	s.recordAudit(ctx, p, "menu.category_updated", "menu_category", cat.ID, requestID, map[string]any{"name": cat.Name, "is_active": cat.IsActive})
	return cat, nil
}

func (s *Service) ListAdminItems(ctx context.Context, p staff.Principal) ([]Item, error) {
	if p.Role != staff.RoleAdmin {
		return nil, ErrForbidden
	}
	return s.repo.ListItems(ctx, p.RestaurantID, true)
}

type CreateItemInput struct {
	CategoryID   string
	Name         string
	Description  string
	PriceMinor   int64
	ImageURL     string
	DisplayOrder int
	RequestID    string
}

func (s *Service) CreateItem(ctx context.Context, p staff.Principal, in CreateItemInput) (Item, error) {
	if p.Role != staff.RoleAdmin {
		return Item{}, ErrForbidden
	}
	name, err := SanitizeLabel(in.Name, 150, "name")
	if err != nil {
		return Item{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	desc, err := SanitizeDescription(in.Description, 1000)
	if err != nil {
		return Item{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	if in.PriceMinor < 0 || in.PriceMinor > MaxPriceMinor {
		return Item{}, fmt.Errorf("%w: price_minor must be between 0 and %d", ErrValidation, MaxPriceMinor)
	}
	imgURL, err := ValidateImageURL(in.ImageURL)
	if err != nil {
		return Item{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	currency, err := s.repo.GetRestaurantCurrency(ctx, p.RestaurantID)
	if err != nil {
		return Item{}, err
	}
	item, err := s.repo.CreateItem(ctx, p.RestaurantID, in.CategoryID, name, desc, in.PriceMinor, currency, imgURL, in.DisplayOrder)
	if err != nil {
		return Item{}, err
	}
	s.recordAudit(ctx, p, "menu.item_created", "menu_item", item.ID, in.RequestID, map[string]any{"price_minor": item.BasePriceMinor})
	return item, nil
}

type UpdateItemInput struct {
	ItemID       string
	CategoryID   *string
	Name         *string
	Description  *string
	PriceMinor   *int64
	ImageURL     *string
	DisplayOrder *int
	RequestID    string
}

func (s *Service) UpdateItem(ctx context.Context, p staff.Principal, in UpdateItemInput) (Item, error) {
	if p.Role != staff.RoleAdmin {
		return Item{}, ErrForbidden
	}
	var namePtr, descPtr, imgPtr *string
	clearImg := false
	if in.Name != nil {
		v, err := SanitizeLabel(*in.Name, 150, "name")
		if err != nil {
			return Item{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
		namePtr = &v
	}
	if in.Description != nil {
		v, err := SanitizeDescription(*in.Description, 1000)
		if err != nil {
			return Item{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
		descPtr = &v
	}
	if in.PriceMinor != nil && (*in.PriceMinor < 0 || *in.PriceMinor > MaxPriceMinor) {
		return Item{}, fmt.Errorf("%w: price_minor must be between 0 and %d", ErrValidation, MaxPriceMinor)
	}
	if in.ImageURL != nil {
		if strings.TrimSpace(*in.ImageURL) == "" {
			clearImg = true
		} else {
			v, err := ValidateImageURL(*in.ImageURL)
			if err != nil {
				return Item{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
			}
			imgPtr = v
		}
	}

	item, err := s.repo.UpdateItem(ctx, p.RestaurantID, in.ItemID, in.CategoryID, namePtr, descPtr, in.PriceMinor, imgPtr, clearImg, in.DisplayOrder)
	if err != nil {
		return Item{}, err
	}
	meta := map[string]any{}
	if in.PriceMinor != nil {
		meta["price_minor"] = *in.PriceMinor
	}
	s.recordAudit(ctx, p, "menu.item_updated", "menu_item", item.ID, in.RequestID, meta)
	return item, nil
}

func (s *Service) SetItemAvailability(ctx context.Context, p staff.Principal, itemID string, available bool, requestID string) (Item, error) {
	if p.Role != staff.RoleAdmin {
		return Item{}, ErrForbidden
	}
	item, err := s.repo.SetItemAvailability(ctx, p.RestaurantID, itemID, available)
	if err != nil {
		return Item{}, err
	}
	s.recordAudit(ctx, p, "menu.item_availability_changed", "menu_item", item.ID, requestID, map[string]any{"is_available": available})
	return item, nil
}

type CreateGroupInput struct {
	ItemID        string
	Name          string
	SelectionType string
	MinSelect     int
	MaxSelect     int
	IsRequired    bool
	DisplayOrder  int
	RequestID     string
}

func (s *Service) CreateCustomizationGroup(ctx context.Context, p staff.Principal, in CreateGroupInput) (CustomizationGroup, error) {
	if p.Role != staff.RoleAdmin {
		return CustomizationGroup{}, ErrForbidden
	}
	name, err := SanitizeLabel(in.Name, 100, "name")
	if err != nil {
		return CustomizationGroup{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	selType := strings.ToUpper(strings.TrimSpace(in.SelectionType))
	if err := ValidateSelectionRules(selType, in.MinSelect, in.MaxSelect, in.IsRequired); err != nil {
		return CustomizationGroup{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	g, err := s.repo.CreateCustomizationGroup(ctx, p.RestaurantID, in.ItemID, name, selType, in.MinSelect, in.MaxSelect, in.IsRequired, in.DisplayOrder)
	if err != nil {
		return CustomizationGroup{}, err
	}
	s.recordAudit(ctx, p, "menu.group_created", "customization_group", g.ID, in.RequestID, map[string]any{"menu_item_id": g.MenuItemID})
	return g, nil
}

type CreateOptionInput struct {
	GroupID         string
	Name            string
	PriceDeltaMinor int64
	IsAvailable     bool
	DisplayOrder    int
	RequestID       string
}

func (s *Service) CreateCustomizationOption(ctx context.Context, p staff.Principal, in CreateOptionInput) (CustomizationOption, error) {
	if p.Role != staff.RoleAdmin {
		return CustomizationOption{}, ErrForbidden
	}
	name, err := SanitizeLabel(in.Name, 100, "name")
	if err != nil {
		return CustomizationOption{}, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	if in.PriceDeltaMinor < 0 || in.PriceDeltaMinor > MaxPriceMinor {
		return CustomizationOption{}, fmt.Errorf("%w: price_delta_minor must be between 0 and %d", ErrValidation, MaxPriceMinor)
	}
	o, err := s.repo.CreateCustomizationOption(ctx, p.RestaurantID, in.GroupID, name, in.PriceDeltaMinor, in.IsAvailable, in.DisplayOrder)
	if err != nil {
		return CustomizationOption{}, err
	}
	s.recordAudit(ctx, p, "menu.option_created", "customization_option", o.ID, in.RequestID, map[string]any{"price_delta_minor": o.PriceDeltaMinor})
	return o, nil
}

// GetGuestMenu returns only active categories and available items for the given restaurant.
func (s *Service) GetGuestMenu(ctx context.Context, restaurantID string, categoryID, search string) (GuestMenuView, error) {
	cats, err := s.repo.ListCategories(ctx, restaurantID, true)
	if err != nil {
		return GuestMenuView{}, err
	}
	items, err := s.repo.ListItems(ctx, restaurantID, false)
	if err != nil {
		return GuestMenuView{}, err
	}

	needle := strings.ToLower(strings.TrimSpace(search))
	itemsByCat := make(map[string][]Item, len(cats))
	for _, it := range items {
		if categoryID != "" && it.CategoryID != categoryID {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(it.Name), needle) && !strings.Contains(strings.ToLower(it.Description), needle) {
			continue
		}
		itemsByCat[it.CategoryID] = append(itemsByCat[it.CategoryID], it)
	}

	out := make([]GuestMenuCategory, 0, len(cats))
	for _, c := range cats {
		if categoryID != "" && c.ID != categoryID {
			continue
		}
		catItems := itemsByCat[c.ID]
		if catItems == nil {
			catItems = []Item{}
		}
		out = append(out, GuestMenuCategory{
			ID:           c.ID,
			Name:         c.Name,
			DisplayOrder: c.DisplayOrder,
			Items:        catItems,
		})
	}
	return GuestMenuView{
		RestaurantID: restaurantID,
		Categories:   out,
	}, nil
}

// GetGuestItemDetail returns an available item and its active customization groups/options.
func (s *Service) GetGuestItemDetail(ctx context.Context, restaurantID, itemID string) (Item, error) {
	return s.repo.GetItemDetail(ctx, restaurantID, itemID, true)
}

func (s *Service) recordAudit(ctx context.Context, p staff.Principal, action, targetType, targetID, requestID string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	s.audit.Record(ctx, audit.Event{
		RestaurantID: &p.RestaurantID,
		ActorType:    audit.ActorStaff,
		ActorID:      &p.StaffUserID,
		Action:       action,
		TargetType:   &targetType,
		TargetID:     &targetID,
		RequestID:    requestID,
		Outcome:      audit.OutcomeSuccess,
		Metadata:     meta,
	})
}
