package cache

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestSet(t *testing.T) {
	store := NewMemoStore("", nil)
	asserts := assert.New(t)

	asserts.NoError(store.Set("123", "321", -1))
}

func TestGet(t *testing.T) {
	store := NewMemoStore("", nil)
	asserts := assert.New(t)
	asserts.NoError(store.Set("123", "321", -1))

	value, ok := store.Get("123")
	asserts.True(ok)
	asserts.Equal("321", value)

	value, ok = store.Get("not_exist")
	asserts.False(ok)
}

func TestDeletes(t *testing.T) {
	store := NewMemoStore("", nil)
	asserts := assert.New(t)
	asserts.NoError(store.Set("123", "321", -1))
	err := store.Delete("", "123")
	asserts.NoError(err)
	_, exist := store.Get("123")
	asserts.False(exist)
}

func TestGetSettings(t *testing.T) {
	store := NewMemoStore("", nil)
	asserts := assert.New(t)
	asserts.NoError(store.Set("test_1", "1", -1))

	values, missed := store.Gets([]string{"1", "2"}, "test_")
	asserts.Equal(map[string]any{"1": "1"}, values)
	asserts.Equal([]string{"2"}, missed)
}

func TestSetSettings(t *testing.T) {
	store := NewMemoStore("", nil)
	asserts := assert.New(t)

	err := store.Sets(map[string]any{"3": "3", "4": "4"}, "test_")
	asserts.NoError(err)
	value1, _ := store.Get("test_3")
	value2, _ := store.Get("test_4")
	asserts.Equal("3", value1)
	asserts.Equal("4", value2)
}

func TestInit(t *testing.T) {
	store := NewMemoStore("", nil)
	asserts := assert.New(t)

	asserts.NotPanics(func() {
		store.DeleteAll()
	})
}
