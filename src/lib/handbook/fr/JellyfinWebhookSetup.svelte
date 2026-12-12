<script lang="ts">
	import { resolve } from "$app/paths";
</script>

<p>
	Le webhook Jellyfin permet à Tickarr de suivre automatiquement ce que vous
	regardez : un titre entre dans votre liste dès que sa lecture commence ou se
	termine dans Jellyfin.
</p>

<p>
	Il faut régler Jellyfin et Tickarr. Chaque étape commence par
	<code>(WATCHARR)</code> ou <code>(JELLYFIN)</code> pour indiquer dans quelle application
	faire le changement. Les noms entre guillemets sont ceux de l'interface de Jellyfin,
	en anglais.
</p>

<ol>
	<li>
		<p><b>(JELLYFIN)</b> Installez le plugin officiel Webhook.</p>
		<p>
			Dans le tableau de bord du serveur, ouvrez le catalogue des plugins,
			cherchez <code>Webhook</code> et installez-le.
		</p>
		<p>
			S'il y a plusieurs plugins Webhook, prenez celui du dépôt
			<code>Jellyfin Stable</code>, publié par <code>jellyfin</code>.
		</p>
	</li>
	<li>
		<p>
			<b>(JELLYFIN)</b> Une fois le plugin installé, un bouton
			<code>Settings</code> apparaît : il ouvre ses réglages.
		</p>
		<p>
			Si Jellyfin vous demande de redémarrer le serveur, faites-le : le bouton
			apparaît ensuite sur la page du plugin.
		</p>
	</li>
	<li>
		<p>
			<b>(WATCHARR)</b> Ouvrez
			<a href={resolve("/server")}>la configuration du serveur</a>, trouvez le
			réglage « Webhook Jellyfin » et activez-le.
		</p>
	</li>
	<li>
		<p>
			<b>(WATCHARR)</b> Un nouveau réglage apparaît en dessous, « Adresse du webhook
			Jellyfin ». Copiez cette adresse pour l'étape suivante.
		</p>
	</li>
	<li>
		<p>
			<b>(JELLYFIN)</b> Cliquez sur <code>Add Generic Destination</code>, puis
			descendez jusqu'aux réglages de la destination.
		</p>
	</li>
	<li>
		<p>
			<b>(JELLYFIN)</b> Dans <code>Webhook Name</code>, mettez
			<code>Tickarr</code> (ou le nom de votre choix).
		</p>
	</li>
	<li>
		<p>
			<b>(JELLYFIN)</b> Collez l'adresse copiée depuis Tickarr dans le champ
			<code>Webhook Url</code>.
		</p>
		<p>
			Attention : l'adresse copiée depuis Tickarr <i>peut</i> être fausse. Selon votre
			installation, il faut parfois remplacer le nom d'hôte par un nom que Jellyfin
			peut joindre pour parler à Tickarr.
		</p>
	</li>
	<li>
		<p>
			<b>(JELLYFIN)</b> Cochez ces types de notification :
		</p>
		<ul>
			<li>
				<p>Playback Start</p>
			</li>

			<li>
				<p>Playback Stop</p>
			</li>

			<li>
				<p>User Data Saved</p>
			</li>
		</ul>
	</li>
	<li>
		<p>
			<b>(JELLYFIN)</b> Cochez les utilisateurs dont les événements doivent être envoyés.
		</p>
	</li>
	<li>
		<p>
			<b>(JELLYFIN)</b> Cochez <code>Send All Properties</code>.
		</p>
	</li>
	<li>
		<p>
			<b>(JELLYFIN)</b> Descendez en bas de la page et cliquez sur
			<code>Save</code>.
		</p>
	</li>
	<li>
		<p>
			C'est fini ! Regardez quelque chose dans Jellyfin et vérifiez que le titre
			apparaît tout seul dans Tickarr.
		</p>
	</li>
</ol>

<h2>Un problème ?</h2>

<p>Commencez par lire les journaux des deux serveurs, Tickarr et Jellyfin.</p>

<p>
	Par exemple, si le journal de Jellyfin montre des erreurs 404 à chaque envoi
	du webhook, vérifiez l'adresse saisie dans <code>Webhook Url</code> : elle est probablement
	fausse.
</p>
