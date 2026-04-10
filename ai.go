package main

var winningCombos = [][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
	{0, 4, 8}, {2, 4, 6},
}

func chooseBotMove(game *Game) int {
	if move, ok := findWinningMove(game.Board, symbolY); ok {
		return move
	}
	if move, ok := findWinningMove(game.Board, symbolX); ok {
		return move
	}
	if game.Board[4] == "" {
		return 4
	}
	for _, move := range []int{0, 2, 6, 8} {
		if game.Board[move] == "" {
			return move
		}
	}
	for _, move := range []int{1, 3, 5, 7} {
		if game.Board[move] == "" {
			return move
		}
	}
	return -1
}

func findWinningMove(board [9]string, symbol string) (int, bool) {
	for _, combo := range winningCombos {
		count := 0
		empty := -1
		for _, idx := range combo {
			switch board[idx] {
			case symbol:
				count++
			case "":
				empty = idx
			}
		}
		if count == 2 && empty >= 0 {
			return empty, true
		}
	}
	return -1, false
}
