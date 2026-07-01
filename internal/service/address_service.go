package service

import (
	"errors"

	"instant_delivery_go/internal/domain"
	"instant_delivery_go/internal/repository"

	"github.com/google/uuid"
)

type AddressService struct {
	repo repository.AddressRepo
}

func NewAddressService(repo repository.AddressRepo) *AddressService {
	return &AddressService{repo: repo}
}

func (s *AddressService) GetAddresses(userID string) ([]domain.Address, error) {
	return s.repo.GetAddresses(userID)
}

func (s *AddressService) CreateAddress(userID string, req *domain.AddressRequest) (*domain.Address, error) {
	uid, err := uuid.Parse(userID)
	if err != nil {
		return nil, errors.New("invalid user ID")
	}
	if req.IsDefault {
		_ = s.repo.ClearDefault(userID)
	}
	a := &domain.Address{
		UserID:      uid,
		Label:       req.Label,
		AddressLine: req.AddressLine,
		Area:        req.Area,
		City:        req.City,
		Latitude:    req.Latitude,
		Longitude:   req.Longitude,
		IsDefault:   req.IsDefault,
	}
	if err := s.repo.CreateAddress(a); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *AddressService) UpdateAddress(userID, addressID string, req *domain.AddressRequest) (*domain.Address, error) {
	a, err := s.repo.GetAddressByID(addressID, userID)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, errors.New("address not found")
	}
	if req.IsDefault {
		_ = s.repo.ClearDefault(userID)
	}
	a.Label = req.Label
	a.AddressLine = req.AddressLine
	a.Area = req.Area
	a.City = req.City
	a.Latitude = req.Latitude
	a.Longitude = req.Longitude
	a.IsDefault = req.IsDefault
	if err := s.repo.UpdateAddress(a); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *AddressService) DeleteAddress(userID, addressID string) error {
	a, err := s.repo.GetAddressByID(addressID, userID)
	if err != nil {
		return err
	}
	if a == nil {
		return errors.New("address not found")
	}
	return s.repo.DeleteAddress(addressID, userID)
}

func (s *AddressService) SetDefault(userID, addressID string) error {
	a, err := s.repo.GetAddressByID(addressID, userID)
	if err != nil {
		return err
	}
	if a == nil {
		return errors.New("address not found")
	}
	_ = s.repo.ClearDefault(userID)
	a.IsDefault = true
	return s.repo.UpdateAddress(a)
}
