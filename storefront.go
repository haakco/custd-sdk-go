package custd

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func (money *StorefrontMoney) UnmarshalJSON(data []byte) error {
	type rawStorefrontMoney StorefrontMoney
	var decoded rawStorefrontMoney
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("decode storefront money: %w", err)
	}
	if len(decoded.Currency) != 3 || strings.IndexFunc(decoded.Currency, func(r rune) bool { return r < 'A' || r > 'Z' }) >= 0 {
		return errors.New("custd: invalid storefront money currency")
	}
	amount, err := strconv.ParseInt(decoded.AmountMinor, 10, 64)
	if err != nil || strconv.FormatInt(amount, 10) != decoded.AmountMinor {
		return errors.New("custd: invalid storefront minor-unit count")
	}
	*money = StorefrontMoney(decoded)
	return nil
}
