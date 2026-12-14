# Idle Tamer Lives

[Português](#português) · [English](#english)

---

## Português

Programa para Windows que assiste às lives dos parceiros do **Idle Tamer: Digital World** na Twitch e na Kick, com várias contas ao mesmo tempo, e abre o jogo (ou outros jogos) dentro dele, cada um com as suas contas e os seus streamers. A janela abre grande, pode maximizar e lembra o tamanho; numa janela estreita a tela vira uma coluna só.

Assistindo às lives, as contas ganham pontos de canal. Com esses pontos você resgata as recompensas "Idle Tamer: +15% de …" (XP, Nascimento ou Variante X por 1 h). O bônus cai no login do jogo ligado àquela conta da Twitch ou da Kick.

### O que ele faz

- **Assiste de verdade.** Baixa o vídeo na menor qualidade (160p, com áudio) e manda os sinais de "assistindo" de cada site. Com a janela fechada, nada é desenhado: o vídeo chega e é descartado. Com a janela aberta, o botão **Ver** toca o mesmo vídeo já baixado, sem baixar de novo. O som começa desligado e vale só para a janela do programa.
- **Várias contas** da Twitch e da Kick. Cada conta assiste 1 live (ou 2, em Twitch e Kick). A mesma live pode estar aberta em contas diferentes. As contas da Twitch e da Kick valem para todos os jogos.
- **Meus jogos.** Cada jogo é um pacote com as suas contas do jogo e os seus streamers. O Idle Tamer já vem pronto: a lista de streamers parceiros é mantida pelo servidor do jogo e se atualiza sozinha. **Adicionar jogo** pede o nome, o site (https), os streamers daquele jogo (um por linha, podem vir depois) e quantas contas (até 4). **Iniciar** abre as contas do jogo e **Parar** fecha.
- **As lives são de um jogo só.** Vários jogos podem rodar juntos, mas todas as contas da Twitch e da Kick assistem os streamers de um jogo, mostrado no canto ("Lives: Idle Tamer") e com o selo "Lives aqui". As lives seguem o jogo que você joga: abrir um jogo leva as lives para ele se o jogo que tinha as lives está fechado; parar o jogo das lives passa elas para outro jogo aberto. Com dois jogos abertos, nada troca sozinho: **Tocar as lives aqui** troca. Sem nenhum jogo aberto, as lives continuam no último. Com um jogo só, nada disso aparece. Quando uma live acaba, a conta passa para o próximo streamer no ar.
- **Pontos e bônus.** Lê o saldo de cada canal e pega o baú de bônus da Twitch. Na aba **Bônus** do Idle Tamer você escolhe o bônus, as horas e as contas. Nos outros jogos, a aba **Bônus** lista os resgates à venda nos streamers daquele jogo: você marca os que são do jogo, escolhe um, quantas vezes e em quais contas. Resgate que pede texto leva o nick de cada conta no jogo (na Kick, esses ainda não são comprados pelo programa). Em todos, **Conferir** mostra quantos pontos serão gastos em quais canais; nada é gasto até você **Confirmar**. Nada é comprado sozinho.
- **Painel.** O Início mostra os pontos ganhos hoje na Twitch e na Kick, os baús, o tempo assistido e as lives tocando. **Streamers**, na página de cada jogo, mostra cada canal com os pontos de cada conta, o ganho do dia e o histórico de 7 e 30 dias. **Atividade** lista o que aconteceu enquanto você não olhava (baús, lives que começaram, bônus comprados, contas que precisam entrar de novo). Tudo fica em `stats.json`, com limite (90 dias, 60 avisos).
- **Jogos dentro da janela.** Até 4 contas por jogo (16 no total), cada uma numa aba, com o login guardado (perfil de navegador separado; remover a conta apaga o login). Cada jogo roda no seu próprio processo e aparece dentro da janela do programa; **Janela separada** tira ele para fora. Cada aba tem **Mutar**. O jogo que não está na tela continua rodando, mas para de desenhar e devolve memória (como uma janela minimizada); o mesmo vale com a janela do programa fechada. Conta fechada não gasta memória.
- **Atualização.** Uma vez por dia o programa procura uma versão nova nas releases deste repositório. Quando há, aparece o botão **Atualizar**: ele baixa o `.exe`, confere o SHA-256 publicado junto e reinicia na versão nova. Nada atualiza sozinho sem o clique.
- **Ícone perto do relógio:** verde assistindo, amarelo quando alguma conta precisa entrar de novo, cinza parado. Pode iniciar com o Windows. Interface em português, inglês e espanhol.

### Segurança

- **O código é aberto** (licença MIT). Tudo o que o programa faz está neste repositório.
- **Twitch:** o login é o oficial para aparelhos. Você confirma um código em twitch.tv/activate, no seu navegador. O programa nunca vê a senha.
- **Kick:** a Kick não tem login para aparelhos, então o programa abre a página da própria kick.com numa janela sua. Você digita a senha no site da Kick. O programa guarda só a sessão que a Kick cria depois do login (o cookie `session_token`) e então sai da conta naquela janela. O código que roda na página está em `windows.go` (`kickCapture`).
- As sessões ficam **cifradas pelo Windows (DPAPI)** em `%APPDATA%\IdleTamerLives\secrets.bin`. Só a sua conta do Windows, neste PC, consegue abrir.
- A janela do programa fala com o motor por um endereço local (127.0.0.1), protegido por uma chave aleatória criada a cada vez que o programa abre.
- Para tirar uma conta: **Twitch e Kick → Sair**. Para apagar tudo: feche o programa e apague a pasta `%APPDATA%\IdleTamerLives`.

### Dados e memória

| Situação | Uso |
|---|---|
| Internet, por live | ~130 a 170 MB por hora (160p com áudio) |
| Só o ícone perto do relógio, 2 lives | ~40 MB de RAM (memória em uso) |
| Com a janela aberta | +~360 MB (quase tudo é do WebView2) |
| Cada jogo aberto | +~350 MB, devolvidos ao fechar |

Cada janela (a do programa, cada jogo, o login da Kick) roda num processo separado. Fechar a janela devolve toda a memória dela. A aba **Início** mostra quanto o programa baixou na sessão, no dia e por hora.

O `.exe` tem uns 18 MB e não precisa instalar nada além do WebView2, que já vem no Windows 10 e 11.

### Como compilar

Precisa do Go (versão do `go.mod`).

```powershell
go test ./...
go build -trimpath -ldflags "-s -w -H windowsgui" -o build/IdleTamerLives.exe .
```

O GitHub Actions compila o `.exe` a cada tag `v*` (`.github/workflows/build.yml`) e cria um rascunho de release com o arquivo e o SHA-256. Só a release publicada chega aos jogadores pelo botão **Atualizar**.

### Avisos

Projeto independente, sem vínculo com a Twitch, a Kick ou a Bandai Namco. Usa o [hls.js](https://github.com/video-dev/hls.js) (Apache-2.0) para tocar o vídeo na janela.

---

## English

A Windows program that watches the lives of **Idle Tamer: Digital World** partners on Twitch and Kick, with several accounts at once, and opens the game (or other games) inside it, each with its own accounts and streamers. The window opens large, can be maximised and remembers its size; in a narrow window the screen becomes a single column.

While watching, the accounts earn channel points. With them you redeem the "Idle Tamer: +15% …" rewards (XP, Birth or Variant X for 1 h). The bonus goes to the game login linked to that Twitch or Kick account.

### What it does

- **Really watches.** It downloads the video at the lowest quality (160p, with audio) and sends each site's "watching" signals. With the window closed nothing is drawn: the video arrives and is discarded. With the window open, **Watch** plays the same downloaded video, without downloading it twice. Sound starts muted and only affects the program's window.
- **Several Twitch and Kick accounts.** Each account watches 1 live (or 2, in Twitch & Kick). The same live can be open on different accounts. The Twitch and Kick accounts serve every game.
- **My games.** Each game is a package with its own game accounts and streamers. Idle Tamer comes ready: its partner streamer list is kept by the game's server and updates by itself. **Add game** asks for the name, the site (https), that game's streamers (one per line, they can come later) and how many accounts (up to 4). **Start** opens the game's accounts and **Stop** closes them.
- **The lives belong to one game.** Several games can run together, but every Twitch and Kick account watches one game's streamers, shown in the corner ("Lives: Idle Tamer") and with the "Lives here" tag. The lives follow the game you play: opening a game takes the lives to it if the game that had them is closed; stopping the lives' game passes them to another open game. With two games open, nothing switches by itself: **Play the lives here** does. With no game open, the lives stay on the last one. With a single game, none of this shows. When a live ends, the account moves to the next live streamer.
- **Points and bonus.** It reads each channel's balance and claims Twitch's bonus chest. In Idle Tamer's **Bonus** tab you pick the bonus, the hours and the accounts. In the other games, the **Bonus** tab lists the rewards on sale in that game's streamers: you mark the ones that belong to the game, then pick one, how many times and on which accounts. A reward that asks for a text gets each account's nick in the game (on Kick, those are not bought by the program yet). In all of them, **Check** shows how many points will be spent on which channels; nothing is spent until you **Confirm**. Nothing is bought by itself.
- **Dashboard.** Home shows the points earned today on Twitch and Kick, the chests, the time watched and the lives playing. **Streamers**, on each game's page, shows each channel with each account's points, today's gain and a 7 and 30 day history. **Activity** lists what happened while you were away (chests, lives that started, bonuses bought, accounts that need to sign in again). It is all kept in `stats.json`, with limits (90 days, 60 events).
- **Games inside the window.** Up to 4 accounts per game (16 in all), each in a tab, with the login kept (a separate browser profile; removing the account deletes the login). Each game runs in its own process and shows inside the program's window; **Separate window** takes it out. Each tab has **Mute**. A game not on screen keeps running, but stops drawing and gives memory back (like a minimized window); the same goes with the program's window closed. A closed account uses no memory.
- **Updates.** Once a day the program looks for a new version in this repository's releases. When there is one, an **Update** button appears: it downloads the `.exe`, checks the SHA-256 published with it and restarts into the new version. Nothing updates without the click.
- **Tray icon:** green when watching, amber when an account needs to sign in again, grey when idle. It can start with Windows. Interface in Portuguese, English and Spanish.

### Security

- **Open source** (MIT license). Everything the program does is in this repository.
- **Twitch:** the official device login. You confirm a code at twitch.tv/activate in your own browser. The program never sees the password.
- **Kick:** Kick has no device login, so the program opens kick.com's own page in a window. You type the password on Kick's site. The program keeps only the session Kick creates after the login (the `session_token` cookie), then signs that window out. The code that runs in the page is in `windows.go` (`kickCapture`).
- Sessions are **encrypted by Windows (DPAPI)** in `%APPDATA%\IdleTamerLives\secrets.bin`. Only your Windows account, on this PC, can open them.
- The window talks to the engine over a local address (127.0.0.1), protected by a random key created each time the program starts.
- To remove an account: **Twitch & Kick → Sign out**. To erase everything: quit the program and delete the `%APPDATA%\IdleTamerLives` folder.

### Data and memory

| Situation | Use |
|---|---|
| Internet, per live | ~130 to 170 MB per hour (160p with audio) |
| Tray icon only, 2 lives | ~40 MB of RAM (working set) |
| Window open | +~360 MB (almost all of it WebView2) |
| Each open game | +~350 MB, returned on close |

Each window (the program's, each game, the Kick login) runs in its own process. Closing a window returns all its memory. The **Home** tab shows how much the program downloaded this session, today and per hour.

The `.exe` is about 18 MB and needs nothing installed besides WebView2, which ships with Windows 10 and 11.

### Building

Requires Go (the version in `go.mod`).

```powershell
go test ./...
go build -trimpath -ldflags "-s -w -H windowsgui" -o build/IdleTamerLives.exe .
```

GitHub Actions builds the `.exe` on every `v*` tag (`.github/workflows/build.yml`) and creates a draft release with the file and its SHA-256. Only a published release reaches players through the **Update** button.

### Notices

Independent project, not affiliated with Twitch, Kick or Bandai Namco. Uses [hls.js](https://github.com/video-dev/hls.js) (Apache-2.0) to play the video in the window.
