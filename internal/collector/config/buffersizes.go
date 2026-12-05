package config

type BufferSizes struct {
	CTLog int `mapstructure:"ctlog"`
}

func (b *BufferSizes) Valid() bool { return b.CTLog > 0 }
