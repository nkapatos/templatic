-- Loaded by adding this directory to 'runtimepath'.
-- Starts the templc tree-sitter parser and attaches the templatic LSP server.
local lsp_bin = os.getenv("TEMPLATIC_LSP") or "/workspace/templatic/bin/templatic-lsp"

local function attach(buf)
	pcall(vim.treesitter.start, buf, "templc")
	if vim.fn.executable(lsp_bin) == 1 then
		vim.lsp.start({
			name = "templatic",
			cmd = { lsp_bin },
			root_dir = vim.fn.getcwd(),
		}, { bufnr = buf })
	end
end

vim.api.nvim_create_autocmd("FileType", {
	pattern = "templc",
	callback = function(args)
		attach(args.buf)
	end,
})

-- Optional: attach the same LSP to plain .templ files too.
vim.api.nvim_create_user_command("TemplaticLsp", function()
	attach(vim.api.nvim_get_current_buf())
end, {})
