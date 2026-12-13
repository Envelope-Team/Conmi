package data

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNetworkCheckpointJSONRoundTrip(t *testing.T) {
	want := NetworkCheckpoint{
		Network:           "arbitrum-one",
		ChainID:           42161,
		NextBlock:         12345,
		CursorInitialized: true,
		AddressStarts:     map[string]uint64{"0xabc|order-1": 12000},
		RecentBlocks:      []BlockCheckpoint{{Number: 12344, Hash: "0xblockhash"}},
		Pending: []Payment{{
			ID: "42161:0xtx:native", OrderID: "order-1", Network: "arbitrum-one",
			AmountWei: "1000000000000000000", Status: StatusConfirming,
		}},
	}
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var got NetworkCheckpoint
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip mismatch:\n got: %#v\nwant: %#v", got, want)
	}
}

func TestWatchedAddressNetworkSelectionFields(t *testing.T) {
	watched := WatchedAddress{Address: "0xabc", OrderID: "o-1", Networks: []string{"base-mainnet"}, StartBlock: 10}
	if watched.Address == "" || watched.OrderID == "" || len(watched.Networks) != 1 || watched.StartBlock != 10 {
		t.Fatalf("unexpected watched address: %#v", watched)
	}
}
