package http

func (s *Server) MapRoutes() error {
	s.Router.Use(Logger())
	v1 := s.Router.Group("/v1/", s.requireDatabaseReady)
	{
		bh := NewBlock(s.Block)
		v1.POST("/blocks", bh.Create)
		v1.GET("/blocks", bh.GetBlocksWithLatestVersion)
		v1.GET("/blocks/:name", bh.GetBlockByName)
		v1.GET("/blocks/:name/versions/:version", bh.GetBlockByNameAndVersion)
	}

	return nil
}
