<script lang="ts">
	import step1 from "../entries/general/AddingToYourWatchlist/step1.png";
	import step2 from "../entries/general/AddingToYourWatchlist/step2.png";
	import step3 from "../entries/general/AddingToYourWatchlist/step3.png";
	import step4 from "../entries/general/AddingToYourWatchlist/step4.png";
	import fullPage from "../entries/general/AddingToYourWatchlist/content-full-page.png";
	import HandbookImage from "@/lib/handbook/internal/HandbookImage.svelte";
</script>

<p>Ajouter des films et des séries à votre liste, c'est le cœur de Tickarr.</p>

<p>
	Votre liste s'affiche sur la page d'accueil dès que vous y avez ajouté quelque
	chose.
</p>

<p>
	Pour commencer, suivez ces étapes pour ajouter votre premier film (ou votre
	première série) :
</p>

<ol>
	<li>
		<p>Cherchez un titre dans la barre de recherche, en haut de la page.</p>
		<p>
			<HandbookImage src={step1} alt="Étape 1" />
		</p>
	</li>
	<li>
		<p>Survolez ou touchez le titre que vous voulez ajouter.</p>
		<p>
			<HandbookImage src={step2} alt="Étape 2" />
		</p>
	</li>
	<li>
		<p>L'icône + (plus) permet de lui donner un statut.</p>
		<p>Statuts disponibles : Terminé, En cours, En pause, Prévu, Abandonné.</p>
		<p>
			<HandbookImage src={step3} alt="Étape 3" />
		</p>
	</li>
	<li>
		<p>Donnez-lui une note.</p>
		<p>
			<HandbookImage src={step4} alt="Étape 4" />
		</p>
	</li>
</ol>

<p>
	Vous pouvez aussi toucher une seconde fois l'affiche sélectionnée : elle ouvre
	la fiche complète du titre, avec toutes les options, dont vos impressions.
</p>

<p>
	<HandbookImage src={fullPage} alt="Fiche complète" />
</p>

<p>
	Les impressions sont tout ce que vous voulez noter ou retenir sur un film ou
	une série : par exemple, ce qui vous a particulièrement plu.
</p>

<p><i>Les captures montrent l'interface d'origine, en anglais.</i></p>
