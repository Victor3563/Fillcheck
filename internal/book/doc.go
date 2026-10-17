// Package book rebuilds the historical limit order book from LOBSTER events: FIFO queues of orders
// by ID on every price level, and the L2 view derived from them. Our own orders never enter it.
package book
